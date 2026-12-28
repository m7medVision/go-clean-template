const _appName = "Go Clean Template";

export function pageTitleText(page: string) {
  return `${page} · ${_appName}`;
}

export function pageTitle(page: string) {
  return { meta: [{ title: pageTitleText(page) }] };
}
