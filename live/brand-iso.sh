#!/bin/bash
# Прави менюто при зареждане ясно: PCchecker — старт / безопасен режим / тест на паметта.
# Сменя само текстовите файлове с менюто в готовото ISO (зареждането и Secure Boot не се пипат).
set -euo pipefail
ISO="$1"
W=$(mktemp -d)
trap 'rm -rf "$W"' EXIT

files=()
grubcfgs=$(xorriso -indev "$ISO" -find /boot/grub -maxdepth 2 -name '*.cfg' 2>/dev/null | tr -d "'" | grep '^/boot/grub/' || true)
sysl=$(xorriso -indev "$ISO" -find /isolinux -maxdepth 1 -name '*.cfg' 2>/dev/null | tr -d "'" | grep '^/isolinux/' || true)
for f in $grubcfgs $sysl; do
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
fi

# Класически GRUB: без тема и картинка, бяло на черно, рамка. Шрифтът с кирилица остава (gfxterm).
for c in "$W"/boot/grub/*.cfg; do
  [ -f "$c" ] || continue
  sed -i -E '/set theme=|background_image|insmod png|insmod jpeg|^\s*export theme/d' "$c"
done
if [ -f "$G" ]; then
  sed -i '1i set color_normal=light-gray/black\nset color_highlight=black/light-gray\nset menu_color_normal=light-gray/black\nset menu_color_highlight=black/light-gray' "$G"
  grep -nE "menuentry|submenu|timeout" "$G" | head -20
fi

# SYSLINUX (стар BIOS) — без кирилица, затова на латиница
for f in "$W"/isolinux/*.cfg; do
  [ -f "$f" ] || continue
  sed -i -E \
    -e 's/Live system \(([a-z0-9-]+) fail-safe mode\)/PCchecker - bezopasen rejim/g' \
    -e 's/Live system \(([a-z0-9-]+)\)/PCchecker - start/g' \
    -e 's/Utilities(\.\.\.)?/Test na pametta (Memtest86+)/g' \
    -e 's/Memory Diagnostic Tool \(memtest86\+\)/Test na pametta (Memtest86+)/g' \
    -e 's/^timeout 0$/timeout 50/' \
    -e '/^\s*menu background/d' \
    -e '/^\s*menu hidden/d' \
    "$f"
done
for f in "$W"/isolinux/*.cfg; do echo "--- ${f#$W}"; grep -E "label|timeout|background|hidden|^ui|include" "$f" | head -12; done

args=()
for f in "${files[@]}"; do args+=(-map "$W$f" "$f"); done
xorriso -indev "$ISO" -outdev "$ISO.new" "${args[@]}" -boot_image any replay >/dev/null 2>&1
mv "$ISO.new" "$ISO"
echo "Менюто при зареждане е сменено."
