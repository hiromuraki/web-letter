// 构建前比对两张语言表的键集合：漏配在界面上只会露出键名，不如在 CI 里直接失败。
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

const directory = new URL("../i18n/", import.meta.url);

function load(name) {
  const raw = readFileSync(fileURLToPath(new URL(name, directory)), "utf8");
  const parsed = JSON.parse(raw);
  if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) {
    throw new Error(name + " is not a json object");
  }

  return parsed;
}

const zh = load("zh-cn.lang");
const en = load("en-us.lang");
const missing = [
  ...Object.keys(zh).filter((key) => !(key in en)),
  ...Object.keys(en).filter((key) => !(key in zh)),
];

if (missing.length > 0) {
  console.error("language files disagree on keys: " + missing.join(", "));
  process.exit(1);
}
