#!/bin/bash
# Прави менюто при зареждане ясно: PCchecker — старт / безопасен режим / тест на паметта.
# Сменя само текстовите файлове с менюто в готовото ISO (зареждането и Secure Boot не се пипат).
set -euo pipefail
ISO="$1"
W=$(mktemp -d)
trap 'rm -rf "$W"' EXIT

files=()
for f in /boot/grub/grub.cfg /isolinux/live.cfg /isolinux/menu.cfg /isolinux/isolinux.cfg /isolinux/utilities.cfg; do
  if xorriso -osirrox on -indev "$ISO" -extract "$f" "$W$f" >/dev/null 2>&1; then
    files+=("$f")
  fi
done
echo "Менюта: ${files[*]}"

# GRUB (UEFI и нов BIOS) — поддържа кирилица
G="$W/boot/grub/grub.cfg"
if [ -f "$G" ]; then
  sed -i -E \
    -e 's/Live system \(([a-z0-9-]+) fail-safe mode\)/PCchecker — безопасен режим (ако не тръгва)/g' \
    -e 's/Live system \(([a-z0-9-]+)\)/PCchecker — старт/g' \
    -e 's/Utilities\.\.\./Тест на паметта и други.../g' \
    -e 's/Memory Diagnostic Tool \(memtest86\+\)/Тест на паметта (Memtest86+)/g' \
    -e 's/UEFI Firmware Settings/Влез в BIOS (UEFI настройки)/g' \
    "$G"
  sed -i -E '/^set timeout=/d; /^set default=/d' "$G"
  sed -i '1i set default=0\nset timeout=5' "$G"
  grep -nE "menuentry|submenu|timeout" "$G" | head -20
fi

# SYSLINUX (стар BIOS) — без кирилица, затова на латиница
for f in "$W"/isolinux/*.cfg; do
  [ -f "$f" ] || continue
  sed -i -E \
    -e 's/Live system \(([a-z0-9-]+) fail-safe mode\)/PCchecker - bezopasen rejim/g' \
    -e 's/Live system \(([a-z0-9-]+)\)/PCchecker - start/g' \
    -e 's/Utilities\.\.\./Test na pametta (Memtest86+).../g' \
    -e 's/Memory Diagnostic Tool \(memtest86\+\)/Test na pametta (Memtest86+)/g' \
    -e 's/^timeout 0$/timeout 50/' \
    "$f"
done
grep -hE "menu label|^timeout" "$W"/isolinux/*.cfg 2>/dev/null | head -20 || true

args=()
for f in "${files[@]}"; do args+=(-map "$W$f" "$f"); done
xorriso -indev "$ISO" -outdev "$ISO.new" "${args[@]}" -boot_image any replay >/dev/null 2>&1
mv "$ISO.new" "$ISO"
echo "Менюто при зареждане е сменено."
