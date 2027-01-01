package hw

import "testing"

const cpuinfo = `processor	: 0
vendor_id	: GenuineIntel
cpu family	: 6
model		: 60
model name	: Intel(R) Core(TM) i3-4150T CPU @ 3.00GHz
stepping	: 3
microcode	: 0x28
physical id	: 0
core id		: 0
flags		: fpu lm sse4_2 popcnt avx avx2 aes vmx

processor	: 1
vendor_id	: GenuineIntel
physical id	: 0
core id		: 1
flags		: fpu

processor	: 2
physical id	: 0
core id		: 0

processor	: 3
physical id	: 0
core id		: 1
`

func TestCPU(t *testing.T) {
	c := parseCPUInfo(cpuinfo, "/nonexistent")
	if c.Model != "Intel Core i3-4150T CPU @ 3.00GHz" || c.Cores != 2 || c.Threads != 4 || c.Sockets != 1 {
		t.Fatalf("%+v", c)
	}
	if !c.Flags["avx2"] || !c.Flags["vmx"] {
		t.Fatal("flags")
	}
}

const dmi = `Handle 0x0007, DMI type 16, 23 bytes
Physical Memory Array
	Maximum Capacity: 64 GB
	Number Of Devices: 4

Handle 0x0008, DMI type 17, 92 bytes
Memory Device
	Size: 16 GB
	Form Factor: DIMM
	Locator: DIMM_A2
	Bank Locator: BANK 1
	Type: DDR4
	Speed: 2133 MT/s
	Manufacturer: Kingston
	Part Number: KF432C16BB/16
	Configured Memory Speed: 2133 MT/s

Handle 0x0009, DMI type 17, 92 bytes
Memory Device
	Size: No Module Installed
	Locator: DIMM_B1
	Type: Unknown

Handle 0x000A, DMI type 17, 92 bytes
Memory Device
	Size: 16 GB
	Locator: ChannelB-DIMM0
	Type: DDR4
	Speed: 3200 MT/s
	Manufacturer: 80CE
	Part Number: M378A2K43EB1-CWE
	Configured Memory Speed: 3200 MT/s
`

func TestMem(t *testing.T) {
	s, max, n := parseDMIMemory(dmi)
	if max != 64 || n != 4 || len(s) != 3 {
		t.Fatalf("max=%d n=%d len=%d", max, n, len(s))
	}
	if s[0].RatedMT != 3200 || s[0].ConfiguredMT != 2133 {
		t.Fatalf("rated %+v", s[0])
	}
	if s[0].Channel() != "A" || s[2].Channel() != "B" {
		t.Fatalf("channels %q %q", s[0].Channel(), s[2].Channel())
	}
	if s[2].Manufacturer != "Samsung" || s[1].SizeMB != 0 {
		t.Fatalf("%+v", s)
	}
}

func TestSmartNVMe(t *testing.T) {
	h := parseSmart(`{"model_name":"X","smart_status":{"passed":true},"power_on_time":{"hours":100},
	"nvme_smart_health_information_log":{"percentage_used":85,"available_spare":100,"available_spare_threshold":10}}`)
	if h.Level != 1 {
		t.Fatalf("%+v", h)
	}
	h = parseSmart(`{"smart_status":{"passed":true},"ata_smart_attributes":{"table":[{"id":197,"name":"Current_Pending_Sector","value":100,"thresh":0,"raw":{"value":8}}]}}`)
	if h.Level != 2 {
		t.Fatalf("%+v", h)
	}
}

func TestRealDisks(t *testing.T) {
	in := []Disk{
		{Name: "fd0", Type: "disk", Size: 4096},
		{Name: "zram0", Type: "disk", Size: 1 << 30},
		{Name: "sr0", Type: "rom", Size: 1 << 30},
		{Name: "sdb", Type: "disk", Size: 0},
		{Name: "nvme0n1", Type: "disk", Size: 17 << 30},
		{Name: "sda", Type: "disk", Size: 500 << 30},
	}
	got := realDisks(in)
	if len(got) != 2 || got[0].Name != "nvme0n1" || got[1].Name != "sda" {
		t.Fatalf("realDisks = %+v", got)
	}
}
