// Rules run on the upload and on every file inside it. meta.severity decides:
// "malicious" rejects and blocks the hash, anything else goes to a moderator.

// Test signature, so the pipeline can be checked without real malware.
rule ModKitsu_Test_Signature
{
    meta:
        severity = "malicious"
    strings:
        $a = "MODKITSU-YARA-TEST-MALWARE"
    condition:
        $a
}

// Indicators of the Fracturiser campaign that spread through Minecraft mods (2023).
rule Fracturiser_Indicators
{
    meta:
        severity = "malicious"
    strings:
        $ip = "85.217.144.130"
        $page = "files-8ie.pages.dev"
        $jar = "libWebGL64.jar"
    condition:
        any of them
}

rule Embedded_Windows_Executable
{
    meta:
        severity = "suspicious"
    strings:
        $dos = "This program cannot be run in DOS mode"
    condition:
        uint16(0) == 0x5A4D and $dos
}

rule Shell_Download_And_Run
{
    meta:
        severity = "suspicious"
    strings:
        $a = "powershell -enc" nocase ascii wide
        $b = "powershell.exe -windowstyle hidden" nocase ascii wide
        $c = /curl [^\n]{0,200}\| ?(ba)?sh/ ascii
    condition:
        any of them
}
