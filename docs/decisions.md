# Decisions log

Owner decisions taken before implementation.

| # | Question | Decision |
|---|---|---|
| 1 | Licence | MIT |
| 2 | Figma variables below the Enterprise plan | match variable-bound properties by value and mark them `variable name unavailable`; a plugin-exported variables JSON import comes later |
| 3 | Android XML resources (`colors.xml`, `dimens.xml`) | discovered in v0.1 |
| 4 | Kotlin Multiplatform DS module | counts for Android and, when Swift code references it, for iOS (v0.2) |
| 5 | Caller-filled anchors for container checks | accepted for v0.2 |
| 6 | Go module path | `github.com/OneXeor-Dev/plumb` |
