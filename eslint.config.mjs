import js from "@eslint/js";
import globals from "globals";

export default [
    { ignores: ["static/js/third-party/**"] },
    {
        files: ["static/js/**/*.{js,jsx}"],
        languageOptions: {
            sourceType: "script",
            parserOptions: { ecmaFeatures: { jsx: true } },
            globals: {
                ...globals.browser,
                React: "readonly",
            },
        },
        rules: {
            ...js.configs.recommended.rules,
            // Classic scripts share top-level declarations through index.html.
            "no-unused-vars": ["error", { vars: "local", caughtErrorsIgnorePattern: "^_" }],
        },
    },
    {
        files: ["static/js/canvas.jsx"],
        languageOptions: {
            globals: {
                fabric: "readonly",
                intersect: "readonly",
                distance: "readonly",
            },
        },
    },
    {
        files: ["static/js/{canvas,list}.jsx"],
        languageOptions: { globals: { biomeColor: "readonly" } },
    },
    {
        files: ["static/js/app.jsx"],
        languageOptions: {
            globals: {
                Cartograph: "readonly",
                PolyList: "readonly",
                Sidebar: "readonly",
                Ping: "readonly",
                Compass: "readonly",
            },
        },
    },
];
