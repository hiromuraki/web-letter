/**
 * ESLint: Vue 3 + TypeScript, correctness only; formatting is left to Prettier.
 *
 * `flat/essential` and `vueTsConfigs.recommended` cover the Vue and TypeScript recommended
 * rules; the trailing prettier config switches off every formatting rule that fights Prettier.
 */
import {
  defineConfigWithVueTs,
  vueTsConfigs,
} from "@vue/eslint-config-typescript";
import prettier from "eslint-config-prettier/flat";
import pluginVue from "eslint-plugin-vue";

export default defineConfigWithVueTs(
  { name: "app/files-to-lint", files: ["**/*.{ts,mts,tsx,vue}"] },
  {
    name: "app/files-to-ignore",
    ignores: ["**/dist/**", "**/node_modules/**"],
  },
  pluginVue.configs["flat/essential"],
  vueTsConfigs.recommended,
  prettier,
);
