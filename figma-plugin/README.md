# plumb variables (Figma development plugin)

Exports the names of the variables bound in the selection, or in the current
page when nothing is selected, as `{"VariableID:…": "name"}` for
`plumb matrix --variables`. The REST variables endpoints need an Enterprise
plan; the Plugin API reads variables on every plan, so names come from here.

1. Figma desktop app → Plugins → Development → Import plugin from manifest →
   pick `manifest.json` in this folder.
2. Open the design file, select the frames (or nothing for the whole page),
   run Plugins → Development → plumb variables.
3. Download `plumb-variables.json` and pass it:
   `plumb matrix --figma <key>:<node> --repo . --variables plumb-variables.json`.

Ids that do not resolve (a library not enabled in the file) are counted in the
summary and left out. The plugin has no network access.
