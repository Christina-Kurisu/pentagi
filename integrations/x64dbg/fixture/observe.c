__declspec(dllimport) void __stdcall Sleep(unsigned long milliseconds);
__declspec(dllimport) __declspec(noreturn) void __stdcall ExitProcess(unsigned int code);

volatile unsigned int fixture_marker = 0x50414c42u;

__declspec(dllexport) __declspec(noinline) unsigned int FixtureProbe(unsigned int value) {
    return value ^ 0x51a1u;
}

void FixtureEntry(void) {
    fixture_marker = FixtureProbe(0x42u);
    Sleep(30000u);
    ExitProcess(0);
}
