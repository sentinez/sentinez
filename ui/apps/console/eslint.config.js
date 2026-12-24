import { nextJsConfig } from "@sentinez/eslint-config/next"

const ROUTING = {
  regex: "^next/(link|navigation|router)$",
  message: "Use @/lib/navigation, or @/lib/navigation-server on the server.",
}

const FRAMEWORK = {
  regex: "^next(/|$)",
  message: "Only app/ and lib/navigation*.ts may import the framework.",
}

const PAGES = {
  regex: "^(@/|(\\.\\./)+)app/",
  message: "Move what pages share to components/, hooks/ or lib/.",
}

/** @type {import("eslint").Linter.Config} */
export default [
  ...nextJsConfig,
  {
    // the routing of the framework goes through lib/navigation
    rules: { "no-restricted-imports": ["error", { patterns: [ROUTING] }] },
  },
  {
    // shared by the pages: they know neither the framework nor a page
    files: ["{components,hooks,lib}/**"],
    rules: {
      "no-restricted-imports": ["error", { patterns: [FRAMEWORK, PAGES] }],
    },
  },
  {
    files: ["lib/navigation.ts", "lib/navigation-server.ts"],
    rules: { "no-restricted-imports": ["error", { patterns: [PAGES] }] },
  },
]
