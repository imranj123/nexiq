# Rhea

Rhea is a GUI library in C11 for editors and tools. It opens native windows on Windows, Linux, and macOS, draws them with Vulkan, and lays widgets out in the manner of Slate. Interfaces can be written in C or in XML. It includes a code editor, docking, glass materials, translations, accessibility, and bindings for C++, Python, Rust, Go, C#, Zig, and LuaJIT.

Rhea 0.1. The public API may still change before 1.0.

The manual is at [arshadaiyoob.github.io/Rhea](https://arshadaiyoob.github.io/Rhea/). In the repository, [docs/index.html](docs/index.html) is that same guide, [docs/xml.html](docs/xml.html) lists every XML tag, and [docs/reference.html](docs/reference.html) lists every C function.

## A first program

```c
#include <Rhea.h>

static void on_quit(Rid button, void* user_data) {
    (void)button;
    (void)user_data;
    Rquit(0);
}

int main(void) {
    if (!Rinit(R_BACKEND_VULKAN)) return 1;

    Rid window = Rwindow_create("Hello", 420, 220, R_WINDOW_DEFAULT);
    Rid box = Rwidget_create(R_WIDGET_VBOX);
    Rpanel_set_spacing(box, 12);
    Rslot_set_halign(box, R_HALIGN_CENTER);
    Rslot_set_valign(box, R_VALIGN_CENTER);
    Rwindow_set_content(window, box);

    Rwidget_add_child(box, Rlabel_create("Hello from Rhea"));
    Rid quit = Rwidget_add_child(box, Rbutton_create("Quit"));
    Rbutton_set_clicked_callback(quit, on_quit, NULL);

    while (Rwait_frame(-1.0)) {}
    Rshutdown();
    return Rget_exit_code();
}
```

The same window in XML:

```xml
<Window Title="Hello" Width="420" Height="220">
    <VBox Spacing="12" Slot.HAlign="Center" Slot.VAlign="Center">
        <Label>Hello from Rhea</Label>
        <Button Text="Quit" OnClicked="app.quit"/>
    </VBox>
</Window>
```

Link an installed Rhea from CMake:

```cmake
find_package(rhea REQUIRED)
target_link_libraries(hello PRIVATE rhea::rhea)
```

## Build

Rhea needs CMake 3.16 or newer and a C11 compiler. On Linux it also needs the X11 development package. Vulkan headers come from the Vulkan SDK when it is installed, and are downloaded during configuration otherwise. The Vulkan library is loaded at run time, not linked.

Each build produces the library, `rheac` (the XML compiler), the IDE (`rhea_designer`), the examples, and the tests.

**macOS**

```sh
xcode-select --install
brew install cmake molten-vk
cmake -S . -B build -DCMAKE_BUILD_TYPE=Release
cmake --build build --parallel
```

Vulkan on macOS goes through MoltenVK. Add `-DCMAKE_OSX_ARCHITECTURES="arm64;x86_64"` for a universal library.

**Linux**

```sh
sudo apt install build-essential cmake git libx11-dev ninja-build   # Debian, Ubuntu
cmake -S . -B build -G Ninja -DCMAKE_BUILD_TYPE=Release
cmake --build build --parallel
ctest --test-dir build --output-on-failure
```

**Windows** (Visual Studio 2022, Developer PowerShell)

```bat
cmake -S . -B build
cmake --build build --config Release --parallel
ctest --test-dir build -C Release --output-on-failure
```

`build.bat` does a Release build. `build.bat debug --test` builds Debug and runs the tests. `generate-cmake.bat` writes `build\rhea.sln`.

Useful options: `RHEA_BUILD_SHARED`, `RHEA_BUILD_EXAMPLES`, `RHEA_BUILD_TESTS`, `RHEA_BUILD_TOOLS`, `RHEA_BACKEND_VULKAN`, and `RHEA_PLATFORM` (`auto`, `win32`, `x11`, `cocoa`, or `null`). The guide lists every option.

Use the library from another CMake project with `find_package(rhea REQUIRED)` after install, or `add_subdirectory(Rhea)` on these sources. The target is `rhea::rhea`.

## Examples

`examples/` holds small programs: `hello`, `editor`, `glass`, `notepad`, `animations`, `workspace`, `components`, `studio`, `themes`, `overlay`, `effects`, `browser`, and Vulkan and OpenGL viewports. `examples/languages/` is the same program written once in each binding.

## Other languages

Bindings live in [bindings/](bindings/README.md). Each one exposes the C API.

| Language | Files |
|---|---|
| C++ | `bindings/cpp/rhea.hpp` |
| Python | `bindings/python/rhea.py` |
| Rust | `bindings/rust/` |
| Go | `bindings/go/rhea/` |
| C# | `bindings/csharp/Rhea.cs` |
| Zig | `bindings/zig/rhea.zig` |
| LuaJIT | `bindings/luajit/rhea.lua` |

## License

Copyright 2026 Arshad Aiyoob. [Apache License, Version 2.0](LICENSE). Third-party components are listed in [THIRD_PARTY.md](THIRD_PARTY.md). See [NOTICE](NOTICE).
