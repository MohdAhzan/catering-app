import type { IconName } from '@/ui/base';
import { useSession } from '@/lib/api';

/**
 * Everything reachable from the + button and the More tab. To add a feature:
 * create its page under src/app/(app), then add one line here. It appears for exactly
 * the people whose role allows it. (The server checks again on every request.)
 */
export interface Feature { title: string; sub?: string; icon: IconName; href: string; any: string[] }

export const quickActions: Feature[] = [
  { title: 'Event expense', sub: 'Groceries, labour, transport, anything else', icon: 'receipt-outline', href: '/expense-form', any: ['expenses.create'] },
  { title: 'Customer payment', sub: 'Advance or balance received', icon: 'cash-outline', href: '/payment-form', any: ['payments.create'] },
  { title: 'New event', sub: 'Booking or enquiry', icon: 'calendar-outline', href: '/event-form', any: ['events.create'] },
  { title: 'Business expense', sub: 'Rent, salaries, bills', icon: 'business-outline', href: '/expense-form?business=1', any: ['business_expenses.manage'] },
  { title: 'New customer', icon: 'person-add-outline', href: '/customer-form', any: ['customers.manage'] },
];

export const menu: { title: string; items: Feature[] }[] = [
  {
    title: 'Every day',
    items: [
      { title: 'Reminders', sub: 'Events, payments and your own', icon: 'alarm-outline', href: '/reminders', any: [] },
      { title: 'Price and profit', sub: 'Charts by guest, item, customer and event type', icon: 'bar-chart-outline', href: '/insights', any: ['reports.view'] },
    ],
  },
  {
    title: 'Money',
    items: [
      { title: 'Invoices', icon: 'document-text-outline', href: '/invoices', any: ['invoices.view'] },
      { title: 'Event expenses', icon: 'receipt-outline', href: '/expenses', any: ['expenses.view'] },
      { title: 'Business expenses', sub: 'Rent, salaries and other overheads', icon: 'business-outline', href: '/business-expenses', any: ['business_expenses.view'] },
    ],
  },
  {
    title: 'Set up',
    items: [
      { title: 'Item catalog', sub: 'Food, services and prices', icon: 'restaurant-outline', href: '/catalog', any: ['items.view'] },
      { title: 'Categories and units', icon: 'pricetags-outline', href: '/lists', any: ['items.update', 'business_expenses.manage'] },
      { title: 'GST', sub: 'Turn on or off, GSTIN and rate', icon: 'calculator-outline', href: '/gst', any: ['settings.manage'] },
      { title: 'Customers', icon: 'people-outline', href: '/customers', any: ['customers.view'] },
    ],
  },
  {
    title: 'Team',
    items: [
      { title: 'Team members', icon: 'person-circle-outline', href: '/team', any: ['users.view'] },
      { title: 'Roles and permissions', icon: 'key-outline', href: '/roles', any: ['users.view', 'roles.manage'] },
      { title: 'Activity log', sub: 'Who changed what, and when', icon: 'time-outline', href: '/activity', any: ['audit_logs.view'] },
    ],
  },
  {
    title: 'App',
    items: [
      { title: 'Company and invoices', sub: 'Name, address, logo, bank details, invoice layout', icon: 'storefront-outline', href: '/settings', any: ['settings.manage'] },
      { title: 'Backup', sub: 'Save a copy to this phone or Google Drive', icon: 'cloud-upload-outline', href: '/backup', any: ['backups.download'] },
      { title: 'My profile', sub: 'Password, appearance and chart colours', icon: 'person-outline', href: '/profile', any: [] },
    ],
  },
];

export function useAllowed() {
  const can = useSession((s) => s.can);
  return (fs: Feature[]) => fs.filter((f) => f.any.length === 0 || f.any.some((p) => can(p)));
}
