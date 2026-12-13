import i18n, { type Config } from 'sveltekit-i18n'

const config: Config = {
  fallbackLocale: 'en',
  initLocale: 'en',

  loaders: [
    { locale: 'en', key: 'calendar', routes: ['/', '/calendar'], loader: async () => (await import('./en/calendar.json')).default },
    { locale: 'en', key: 'clock', routes: [/^\/clock/], loader: async () => (await import('./en/clock.json')).default },
    { locale: 'en', key: 'common', loader: async () => (await import('./en/common.json')).default },
    { locale: 'en', key: 'dashboard', routes: ['/'], loader: async () => (await import('./en/dashboard.json')).default },
    { locale: 'en', key: 'settings', routes: [/^\/settings/], loader: async () => (await import('./en/settings.json')).default },
    { locale: 'en', key: 'weather', routes: ['/', '/weather', '/settings/weather'], loader: async () => (await import('./en/weather.json')).default },

    { locale: 'de', key: 'calendar', routes: ['/', '/calendar'], loader: async () => (await import('./de/calendar.json')).default },
    { locale: 'de', key: 'clock', routes: [/^\/clock/], loader: async () => (await import('./de/clock.json')).default },
    { locale: 'de', key: 'common', loader: async () => (await import('./de/common.json')).default },
    { locale: 'de', key: 'dashboard', routes: ['/'], loader: async () => (await import('./de/dashboard.json')).default },
    { locale: 'de', key: 'settings', routes: [/^\/settings/], loader: async () => (await import('./de/settings.json')).default },
    { locale: 'de', key: 'weather', routes: ['/', '/weather', '/settings/weather'], loader: async () => (await import('./de/weather.json')).default },

    { locale: 'es', key: 'calendar', routes: ['/', '/calendar'], loader: async () => (await import('./es/calendar.json')).default },
    { locale: 'es', key: 'clock', routes: [/^\/clock/], loader: async () => (await import('./es/clock.json')).default },
    { locale: 'es', key: 'common', loader: async () => (await import('./es/common.json')).default },
    { locale: 'es', key: 'dashboard', routes: ['/'], loader: async () => (await import('./es/dashboard.json')).default },
    { locale: 'es', key: 'settings', routes: [/^\/settings/], loader: async () => (await import('./es/settings.json')).default },
    { locale: 'es', key: 'weather', routes: ['/', '/weather', '/settings/weather'], loader: async () => (await import('./es/weather.json')).default },

    { locale: 'uk', key: 'calendar', routes: ['/', '/calendar'], loader: async () => (await import('./uk/calendar.json')).default },
    { locale: 'uk', key: 'clock', routes: [/^\/clock/], loader: async () => (await import('./uk/clock.json')).default },
    { locale: 'uk', key: 'common', loader: async () => (await import('./uk/common.json')).default },
    { locale: 'uk', key: 'dashboard', routes: ['/'], loader: async () => (await import('./uk/dashboard.json')).default },
    { locale: 'uk', key: 'settings', routes: [/^\/settings/], loader: async () => (await import('./uk/settings.json')).default },
    { locale: 'uk', key: 'weather', routes: ['/', '/weather', '/settings/weather'], loader: async () => (await import('./uk/weather.json')).default },

    { locale: 'ar', key: 'calendar', routes: ['/', '/calendar'], loader: async () => (await import('./ar/calendar.json')).default },
    { locale: 'ar', key: 'clock', routes: [/^\/clock/], loader: async () => (await import('./ar/clock.json')).default },
    { locale: 'ar', key: 'common', loader: async () => (await import('./ar/common.json')).default },
    { locale: 'ar', key: 'dashboard', routes: ['/'], loader: async () => (await import('./ar/dashboard.json')).default },
    { locale: 'ar', key: 'settings', routes: [/^\/settings/], loader: async () => (await import('./ar/settings.json')).default },
    { locale: 'ar', key: 'weather', routes: ['/', '/weather', '/settings/weather'], loader: async () => (await import('./ar/weather.json')).default }
  ]
}

export const { t, loading, locales, locale, loadTranslations, setLocale, setRoute } = new i18n(config)
