# Brand

`financeplus-icon.svg`: the app icon, a square with a 22.7% radius in light `accent` (#6a45d8) and the plus sign in white. The colors are fixed in the file (the SVG is used as an image); it works in both themes because it brings its own background. Use from 16px up; generate the Wails PNG and ICO from it. It is provisional, until a drawn icon replaces it: render the SVG at 1024 px with a transparent background to `build/appicon.png`, then `wails3 generate icons` (the `generate:icons` task). The macOS `appicon.icon` and `Assets.car` are still the Wails ones, since macOS is not built.

There is no drawn logotype: the name is written "FinancePlus" in Manrope 800, with "Plus" in `accent-ink`.
