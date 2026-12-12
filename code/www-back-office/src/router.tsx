import { createBrowserRouter } from 'react-router'

import { ProtectedRoute } from '@/components/layout/protected-route'
import { AdminsPage } from '@/pages/admins'
import { AnalyticsPage } from '@/pages/analytics'
import { AppUserDetailPage } from '@/pages/app-user-detail'
import { AppUsersPage } from '@/pages/app-users'
import { BoxPlansPage } from '@/pages/box-plans'
import { CheckoutSwitchPage } from '@/pages/checkout-switch'
import { CredentialSharePage } from '@/pages/credential-share'
import { CustomerDetailPage } from '@/pages/customer-detail'
import { DashboardPage } from '@/pages/dashboard'
import { CustomersPage } from '@/pages/customers'
import { DevToolsPage } from '@/pages/dev-tools'
import { LeadsPage } from '@/pages/leads'
import { LoginPage } from '@/pages/login'
import { ModerationPage } from '@/pages/moderation'
import { OrderDetailPage } from '@/pages/order-detail'
import { OrdersPage } from '@/pages/orders'
import { PromoCodesPage } from '@/pages/promo-codes'
import { StagingDbPage } from '@/pages/staging-db'
import { SubscriptionsPage } from '@/pages/subscriptions'
import { SubscriptionPlansPage } from '@/pages/subscription-plans'
import { TutorialsPage } from '@/pages/tutorials'
import { VideosPage } from '@/pages/videos'

export const router = createBrowserRouter([
  { path: '/login', element: <LoginPage /> },
  // Public, deliberately outside ProtectedRoute's children: the recipient
  // of a credential-share link has no back-office session yet.
  { path: '/credential/:token', element: <CredentialSharePage /> },
  {
    path: '/',
    element: <ProtectedRoute />,
    children: [
      { index: true, element: <DashboardPage /> },
      { path: 'orders', element: <OrdersPage /> },
      { path: 'orders/:id', element: <OrderDetailPage /> },
      { path: 'subscriptions', element: <SubscriptionsPage /> },
      { path: 'box-plans', element: <BoxPlansPage /> },
      { path: 'subscription-plans', element: <SubscriptionPlansPage /> },
      { path: 'videos', element: <VideosPage /> },
      { path: 'promo-codes', element: <PromoCodesPage /> },
      { path: 'customers', element: <CustomersPage /> },
      { path: 'customers/:id', element: <CustomerDetailPage /> },
      { path: 'app-users', element: <AppUsersPage /> },
      { path: 'app-users/:id', element: <AppUserDetailPage /> },
      { path: 'leads', element: <LeadsPage /> },
      { path: 'analytics', element: <AnalyticsPage /> },
      { path: 'dev-tools', element: <DevToolsPage /> },
      { path: 'checkout-switch', element: <CheckoutSwitchPage /> },
      { path: 'admins', element: <AdminsPage /> },
      { path: 'staging-db', element: <StagingDbPage /> },
      { path: 'moderation', element: <ModerationPage /> },
      { path: 'tutorials', element: <TutorialsPage /> },
    ],
  },
])
