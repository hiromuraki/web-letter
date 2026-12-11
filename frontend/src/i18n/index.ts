import enUsRaw from "../../i18n/en-us.lang?raw";
import zhCnRaw from "../../i18n/zh-cn.lang?raw";

export type Language = "zh-cn" | "en-us";

type Table = Record<string, string>;

function parseTable(raw: string, name: string): Table {
  const parsed: unknown = JSON.parse(raw);
  if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) {
    throw new Error(name + " is not a json object");
  }

  return parsed as Table;
}

const tables: Record<Language, Table> = {
  "zh-cn": parseTable(zhCnRaw, "zh-cn.lang"),
  "en-us": parseTable(enUsRaw, "en-us.lang"),
};

// 语言只跟随浏览器：页面没有切换入口，也没必要记住选择。
function detectLanguage(): Language {
  return window.navigator.language.toLowerCase().startsWith("zh")
    ? "zh-cn"
    : "en-us";
}

export const language: Language = detectLanguage();

// 未配置的键原样返回键名：漏配要能在界面上一眼看见，不做回退。
export function t(
  key: string,
  args: readonly (string | number)[] = [],
): string {
  const template = tables[language][key] ?? key;

  return template.replace(/\{(\d+)\}/g, (placeholder, index: string) => {
    const value = args[Number(index)];

    return value === undefined ? placeholder : String(value);
  });
}

export function initLanguage(): void {
  document.documentElement.lang = language;
  document.title = t("app.title");
}
