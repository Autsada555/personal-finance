import i18n from 'i18next'
import { initReactI18next } from 'react-i18next'

void i18n.use(initReactI18next).init({
  fallbackLng: 'en',
  lng: 'th',
  interpolation: { escapeValue: false },
  resources: {
    th: {
      translation: {
        dashboard: 'ภาพรวม',
        accounts: 'บัญชี',
		transactions: 'รายการเงิน',
        planning: 'แผนการเงิน',
        portfolio: 'การลงทุน',
        data: 'ข้อมูล',
        signOut: 'ออกจากระบบ',
        welcome: 'มองเห็นภาพเงินของคุณอย่างชัดเจน',
      },
    },
    en: {
      translation: {
        dashboard: 'Overview',
        accounts: 'Accounts',
        transactions: 'Transactions',
        planning: 'Planning',
        portfolio: 'Investments',
        data: 'Data',
        signOut: 'Sign out',
        welcome: 'See your money clearly',
      },
    },
  },
})

export default i18n
