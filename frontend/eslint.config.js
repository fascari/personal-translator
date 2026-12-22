import js from "@eslint/js";
import jsxA11y from "eslint-plugin-jsx-a11y";
import reactHooks from "eslint-plugin-react-hooks";
import globals from "globals";
import tseslint from "typescript-eslint";

const nativeInteractiveElements =
  "JSXOpeningElement[name.name=/^(a|button|input|select|textarea|details|summary)$/]";

export default tseslint.config(
  { ignores: ["dist", "bindings", "node_modules"] },
  js.configs.recommended,
  {
    files: ["**/*.{ts,tsx}"],
    extends: [
      tseslint.configs.strictTypeChecked,
      tseslint.configs.stylisticTypeChecked,
      reactHooks.configs.flat.recommended,
      jsxA11y.flatConfigs.strict,
    ],
    settings: {
      "jsx-a11y": {
        components: {
          Button: "button",
          Input: "input",
          Link: "a",
          TextArea: "textarea",
        },
      },
    },
    languageOptions: {
      globals: globals.browser,
      parserOptions: {
        projectService: true,
        tsconfigRootDir: import.meta.dirname,
      },
    },
    rules: {
      "jsx-a11y/control-has-associated-label": "error",
      "no-restricted-syntax": [
        "error",
        {
          selector: nativeInteractiveElements,
          message:
            "Build interactive elements on React Aria Components, not native HTML elements.",
        },
      ],
    },
  },
  {
    files: ["**/*.test.{ts,tsx}"],
    rules: { "no-restricted-syntax": "off" },
  },
  {
    files: ["**/*.js"],
    extends: [tseslint.configs.disableTypeChecked],
    languageOptions: { globals: globals.node },
  },
);
