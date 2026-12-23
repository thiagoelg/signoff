// Layers, from the bottom up. A module may import only from the layers listed for it.
const layers = {
  theme: [],
  lib: [],
  api: [],
  text: ["lib"],
  diff: ["lib", "api", "text"],
  code: ["lib", "api", "text"],
  ui: ["lib", "api"],
  state: ["lib", "api", "ui"],
  features: ["lib", "api", "text", "diff", "code", "ui", "state"],
};

module.exports = {
  forbidden: [
    { name: "no-circular", severity: "error", from: {}, to: { circular: true } },
    {
      name: "no-orphans",
      severity: "error",
      from: { orphan: true, pathNot: ["\\.d\\.ts$", "\\.test\\.ts$", "src/main\\.tsx$"] },
      to: {},
    },
    ...Object.entries(layers).map(([name, allowed]) => ({
      name: `${name}-boundary`,
      comment: `src/${name} may import only: ${allowed.join(", ") || "nothing"}`,
      severity: "error",
      from: { path: `^src/${name}/` },
      to: { path: "^src/", pathNot: [name, ...allowed].map((l) => `^src/${l}/`) },
    })),
    {
      name: "layers-have-one-entrance",
      comment: "Other layers may use these only through their index file.",
      severity: "error",
      from: { path: "^src/([^/]+)/" },
      to: { path: "^src/(theme|api|text|diff|code|ui|state)/", pathNot: ["^src/$1/", "^src/[^/]+/index\\.ts$"] },
    },
    {
      name: "features-are-independent",
      comment: "A feature may use another feature only through its index file.",
      severity: "error",
      from: { path: "^src/features/([^/]+)/" },
      to: { path: "^src/features/([^/]+)/", pathNot: ["^src/features/$1/", "^src/features/[^/]+/index\\.tsx?$"] },
    },
  ],
  options: {
    doNotFollow: { path: "node_modules" },
    tsConfig: { fileName: "tsconfig.json" },
    tsPreCompilationDeps: true,
    enhancedResolveOptions: { extensions: [".ts", ".tsx", ".css"] },
  },
};
