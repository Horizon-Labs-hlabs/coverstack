// A dictionary and a store – enough for two languages, without a dependency.
import { useSyncExternalStore } from "react";
import { de } from "./de";
import { en } from "./en";

export type Key = keyof typeof de;
export type Lang = "de" | "en";
const dict: Record<Lang, Record<Key, string>> = { de, en };

function initial(): Lang {
  const stored = localStorage.getItem("cs.lang");
  if (stored === "de" || stored === "en") return stored;
  return navigator.language.toLowerCase().startsWith("de") ? "de" : "en";
}
let lang: Lang = typeof localStorage === "undefined" ? "de" : initial();
if (typeof document !== "undefined") document.documentElement.lang = lang;
const listeners = new Set<() => void>();

export const getLang = () => lang;
export function setLang(l: Lang) {
  lang = l;
  localStorage.setItem("cs.lang", l);
  document.documentElement.lang = l;
  listeners.forEach((f) => f());
}

export function t(key: Key, vars?: Record<string, string | number>): string {
  const s = dict[lang][key];
  return vars ? s.replace(/\{(\w+)\}/g, (m, k: string) => (k in vars ? String(vars[k]) : m)) : s;
}
/** Translates a key built at runtime; falls back to the raw value. */
export const tx = (key: string, fallback = key): string => (key in de ? t(key as Key) : fallback);

export function useLang(): Lang {
  return useSyncExternalStore((f) => { listeners.add(f); return () => listeners.delete(f); }, () => lang);
}
