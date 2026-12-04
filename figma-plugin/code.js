// Exports the names of the variables bound in the selection (or the whole
// current page when nothing is selected), keyed by the same variable ids the
// REST API puts in boundVariables: {"VariableID:…": "Color/Surface/Raised"}.
// Works on every plan: plugins read variables, the REST variables endpoints
// need Enterprise. Nothing leaves the file except through the UI below.
figma.showUI(__html__, { width: 520, height: 380 });

function collect(value, ids) {
  if (!value || typeof value !== "object") return;
  if (Array.isArray(value)) {
    value.forEach((v) => collect(v, ids));
    return;
  }
  if (value.type === "VARIABLE_ALIAS" && typeof value.id === "string") {
    ids.add(value.id);
    return;
  }
  Object.keys(value).forEach((k) => collect(value[k], ids));
}

function visit(node, ids) {
  if ("boundVariables" in node) collect(node.boundVariables, ids);
  for (const key of ["fills", "strokes"]) {
    if (key in node && Array.isArray(node[key])) {
      node[key].forEach((paint) => collect(paint.boundVariables, ids));
    }
  }
  if ("children" in node) node.children.forEach((c) => visit(c, ids));
}

(async () => {
  const selection = figma.currentPage.selection;
  const roots = selection.length ? selection : [figma.currentPage];
  const ids = new Set();
  roots.forEach((r) => visit(r, ids));
  const names = {};
  let missing = 0;
  for (const id of Array.from(ids).sort()) {
    const v = await figma.variables.getVariableByIdAsync(id);
    if (v) names[id] = v.name;
    else missing++;
  }
  figma.ui.postMessage({
    json: JSON.stringify(names, null, 2),
    summary: `${Object.keys(names).length} variables named, ${missing} not resolvable (library not enabled?) — from ${selection.length ? "the selection" : "the current page"}`,
  });
})();
