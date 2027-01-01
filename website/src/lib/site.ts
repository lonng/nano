export const SITE_URL = 'https://nanogg.dev';
export const SITE_TITLE = 'Nano';
export const SITE_DESCRIPTION =
  'Lightweight, high-performance Go game server networking framework with single-goroutine scheduling, binary wire protocol, and built-in gRPC clustering.';
export const REPO_URL = 'https://github.com/nano-ecosystem/nano';
export const ECOSYSTEM_URL = 'https://github.com/nano-ecosystem';
export const PKG_URL = 'https://pkg.go.dev/github.com/nano-ecosystem/nano';
export const DISCORD_URL = 'https://discord.gg/eHEDrBH5PV';
export const REDDIT_URL = 'https://www.reddit.com/r/nanolabs/';
export const EDIT_BASE = `${REPO_URL}/edit/main/`;

export const LOCALES = [
  { code: 'en', name: 'English', htmlLang: 'en', ogLocale: 'en_US' },
  { code: 'zh-CN', name: '简体中文', htmlLang: 'zh-CN', ogLocale: 'zh_CN' },
  { code: 'zh-TW', name: '繁體中文', htmlLang: 'zh-TW', ogLocale: 'zh_TW' },
  { code: 'ja', name: '日本語', htmlLang: 'ja', ogLocale: 'ja_JP' },
  { code: 'ko', name: '한국어', htmlLang: 'ko', ogLocale: 'ko_KR' },
  { code: 'es', name: 'Español', htmlLang: 'es', ogLocale: 'es_ES' },
] as const;

export type Locale = (typeof LOCALES)[number]['code'];
export const NON_DEFAULT_LOCALES: Exclude<Locale, 'en'>[] = ['zh-CN', 'zh-TW', 'ja', 'ko', 'es'];

export const BASE = `${import.meta.env.BASE_URL.replace(/\/+$/, '')}/`;

export function url(path = ''): string {
  const joined = `${BASE}${path.replace(/^\/+/, '')}`;
  return joined.length > 1 ? joined.replace(/\/+$/, '') : joined;
}

export function localeHome(locale: Locale): string {
  return locale === 'en' ? url('') : url(locale);
}

export function localeDocHref(locale: Locale, slug: string): string {
  return locale === 'en' ? url(`docs/${slug}`) : url(`${locale}/docs/${slug}`);
}

export function localeReleasesHref(locale: Locale): string {
  return locale === 'en' ? url('releases') : url(`${locale}/releases`);
}

export interface UiStrings {
  docs: string;
  releases: string;
  search: string;
  searchPlaceholder: string;
  appearance: string;
  system: string;
  light: string;
  dark: string;
  language: string;
  skipToContent: string;
  toc: string;
  prev: string;
  next: string;
  editOnGitHub: string;
  viewMarkdown: string;
  copy: string;
  copied: string;
  onThisPage: string;
  menu: string;
  footerTagline: string;
  footerDocs: string;
  footerResources: string;
  footerCommunity: string;
  releasesTitle: string;
  releasesDesc: string;
  groups: Record<'start' | 'protocol' | 'production' | 'reference', string>;
}

export const UI: Record<Locale, UiStrings> = {
  en: {
    docs: 'Docs',
    releases: 'Releases',
    search: 'Search',
    searchPlaceholder: 'Search documentation…',
    appearance: 'Appearance',
    system: 'System',
    light: 'Light',
    dark: 'Dark',
    language: 'Language',
    skipToContent: 'Skip to content',
    toc: 'On this page',
    prev: 'Previous',
    next: 'Next',
    editOnGitHub: 'Edit this page on GitHub',
    viewMarkdown: 'View as Markdown',
    copy: 'Copy',
    copied: 'Copied',
    onThisPage: 'On this page',
    menu: 'Menu',
    footerTagline: 'Lightweight, high-performance Go game server framework.',
    footerDocs: 'Documentation',
    footerResources: 'Resources',
    footerCommunity: 'Community',
    releasesTitle: 'Releases',
    releasesDesc: 'Complete release history and changelog for Nano.',
    groups: {
      start: 'Getting Started',
      protocol: 'Wire Protocol',
      production: 'Architecture & Production',
      reference: 'Reference',
    },
  },
  'zh-CN': {
    docs: '文档',
    releases: '版本发布',
    search: '搜索',
    searchPlaceholder: '搜索文档…',
    appearance: '外观',
    system: '跟随系统',
    light: '浅色',
    dark: '深色',
    language: '语言',
    skipToContent: '跳到正文',
    toc: '本页内容',
    prev: '上一页',
    next: '下一页',
    editOnGitHub: '在 GitHub 上编辑此页',
    viewMarkdown: '查看 Markdown 原文',
    copy: '复制',
    copied: '已复制',
    onThisPage: '本页内容',
    menu: '菜单',
    footerTagline: '轻量、高性能的 Go 游戏服务器网络框架。',
    footerDocs: '文档指南',
    footerResources: '开发资源',
    footerCommunity: '社区交流',
    releasesTitle: '版本发布',
    releasesDesc: 'Nano 完整版本演进历史与变更日志。',
    groups: {
      start: '快速入门',
      protocol: '通信协议',
      production: '架构与生产实践',
      reference: '参考手册',
    },
  },
  'zh-TW': {
    docs: '文件',
    releases: '版本發佈',
    search: '搜尋',
    searchPlaceholder: '搜尋文件…',
    appearance: '外觀',
    system: '跟隨系統',
    light: '淺色',
    dark: '深色',
    language: '語言',
    skipToContent: '跳至正文',
    toc: '本頁目錄',
    prev: '上一頁',
    next: '下一頁',
    editOnGitHub: '在 GitHub 上編輯此頁',
    viewMarkdown: '檢視 Markdown 原文',
    copy: '複製',
    copied: '已複製',
    onThisPage: '本頁目錄',
    menu: '選單',
    footerTagline: '輕量、高效能的 Go 遊戲伺服器網路框架。',
    footerDocs: '文件指南',
    footerResources: '開發資源',
    footerCommunity: '社群交流',
    releasesTitle: '版本發佈',
    releasesDesc: 'Nano 完整版本演進歷史與變更日誌。',
    groups: {
      start: '快速上手',
      protocol: '通訊協定',
      production: '架構與正式環境',
      reference: '參考手冊',
    },
  },
  ja: {
    docs: 'ドキュメント',
    releases: 'リリース',
    search: '検索',
    searchPlaceholder: 'ドキュメントを検索…',
    appearance: '外観',
    system: 'システム',
    light: 'ライト',
    dark: 'ダーク',
    language: '言語',
    skipToContent: '本文へ移動',
    toc: 'このページの内容',
    prev: '前へ',
    next: '次へ',
    editOnGitHub: 'GitHub でこのページを編集',
    viewMarkdown: 'Markdown を表示',
    copy: 'コピー',
    copied: 'コピーしました',
    onThisPage: 'このページの内容',
    menu: 'メニュー',
    footerTagline: '軽量・高性能な Go 製ゲームサーバーネットワーキングフレームワーク。',
    footerDocs: 'ドキュメント',
    footerResources: 'リソース',
    footerCommunity: 'コミュニティ',
    releasesTitle: 'リリース履歴',
    releasesDesc: 'Nano のリリース履歴と変更ログ。',
    groups: {
      start: 'はじめに',
      protocol: '通信プロトコル',
      production: 'アーキテクチャと運用',
      reference: 'リファレンス',
    },
  },
  ko: {
    docs: '문서',
    releases: '릴리스',
    search: '검색',
    searchPlaceholder: '문서 검색…',
    appearance: '테마',
    system: '시스템',
    light: '라이트',
    dark: '다크',
    language: '언어',
    skipToContent: '본문으로 건너뛰기',
    toc: '이 페이지 목차',
    prev: '이전',
    next: '다음',
    editOnGitHub: 'GitHub에서 이 페이지 편집',
    viewMarkdown: 'Markdown 보기',
    copy: '복사',
    copied: '복사됨',
    onThisPage: '이 페이지 목차',
    menu: '메뉴',
    footerTagline: '경량 고성능 Go 게임 서버 네트워킹 프레임워크.',
    footerDocs: '문서',
    footerResources: '리소스',
    footerCommunity: '커뮤니티',
    releasesTitle: '릴리스',
    releasesDesc: 'Nano의 전체 릴리스 기록 및 변경 로그.',
    groups: {
      start: '시작하기',
      protocol: '통신 프로토콜',
      production: '아키텍처 및 운영',
      reference: '레퍼런스',
    },
  },
  es: {
    docs: 'Documentación',
    releases: 'Versiones',
    search: 'Buscar',
    searchPlaceholder: 'Buscar en la documentación…',
    appearance: 'Apariencia',
    system: 'Sistema',
    light: 'Claro',
    dark: 'Oscuro',
    language: 'Idioma',
    skipToContent: 'Saltar al contenido',
    toc: 'En esta página',
    prev: 'Anterior',
    next: 'Siguiente',
    editOnGitHub: 'Editar esta página en GitHub',
    viewMarkdown: 'Ver como Markdown',
    copy: 'Copiar',
    copied: 'Copiado',
    onThisPage: 'En esta página',
    menu: 'Menú',
    footerTagline: 'Framework ligero y de alto rendimiento en Go para servidores de juegos.',
    footerDocs: 'Documentación',
    footerResources: 'Recursos',
    footerCommunity: 'Comunidad',
    releasesTitle: 'Versiones',
    releasesDesc: 'Historial completo de versiones y registro de cambios de Nano.',
    groups: {
      start: 'Primeros pasos',
      protocol: 'Protocolo de red',
      production: 'Arquitectura y producción',
      reference: 'Referencia',
    },
  },
};
