import { Routes } from '@angular/router';
import { authGuard } from './core/guards/auth-guard';
import { adminGuard } from './core/guards/admin-guard';
import { feedGuard } from './core/guards/feed-guard';

export const routes: Routes = [
  { path: '', redirectTo: '/feed', pathMatch: 'full' },
  {
    path: 'login',
    loadComponent: () => import('./features/auth/pages/login/login').then((m) => m.Login),
  },
  {
    path: 'oauth/consent',
    canActivate: [authGuard],
    loadComponent: () =>
      import('./features/auth/pages/oauth-consent/oauth-consent').then((m) => m.OAuthConsent),
  },
  {
    path: 'legal/notice',
    loadComponent: () =>
      import('./features/legal/pages/legal-document/legal-document').then(
        (m) => m.LegalDocumentPage,
      ),
    data: { type: 'legal-notice' },
  },
  {
    path: 'legal/privacy',
    loadComponent: () =>
      import('./features/legal/pages/legal-document/legal-document').then(
        (m) => m.LegalDocumentPage,
      ),
    data: { type: 'privacy' },
  },
  {
    path: '',
    loadComponent: () =>
      import('./layouts/authenticated-layout/authenticated-layout').then(
        (m) => m.AuthenticatedLayout,
      ),
    children: [
      {
        path: 'feed',
        canActivate: [authGuard, feedGuard],
        loadComponent: () => import('./features/feed/pages/feed/feed').then((m) => m.Feed),
      },
      {
        path: 'dashboard',
        redirectTo: '/profile',
        pathMatch: 'full',
      },
      {
        path: 'profile',
        canActivate: [authGuard],
        loadComponent: () =>
          import('./features/profile/pages/user-profile/user-profile').then((m) => m.UserProfile),
      },
      {
        path: 'profiles',
        canActivate: [authGuard],
        loadComponent: () =>
          import('./features/profile/pages/search/search').then((m) => m.ProfileSearchPage),
      },
      {
        path: 'workouts',
        children: [
          {
            path: '',
            canActivate: [authGuard],
            loadComponent: () =>
              import('./features/workouts/pages/list/workouts').then((m) => m.Workouts),
          },
          {
            path: 'add',
            canActivate: [authGuard],
            loadComponent: () =>
              import('./features/workouts/pages/create/workout-create').then(
                (m) => m.WorkoutCreate,
              ),
          },
          {
            path: ':id',
            loadComponent: () =>
              import('./features/workouts/pages/detail/workout-detail').then(
                (m) => m.WorkoutDetailPage,
              ),
          },
          {
            path: ':id/edit',
            canActivate: [authGuard],
            loadComponent: () =>
              import('./features/workouts/pages/create/workout-create').then(
                (m) => m.WorkoutCreate,
              ),
          },
          {
            path: ':id/create-route-segment',
            canActivate: [authGuard],
            loadComponent: () =>
              import('./features/route-segments/pages/create-workout/create-workout-route-segment').then(
                (m) => m.CreateWorkoutRouteSegmentPage,
              ),
          },
        ],
      },
      {
        path: 'tours',
        canActivate: [authGuard],
        children: [
          {
            path: '',
            loadComponent: () => import('./features/tours/pages/list/tours').then((m) => m.Tours),
          },
          {
            path: 'statistics',
            loadComponent: () =>
              import('./features/tours/pages/statistics/tour-statistics').then(
                (m) => m.TourStatisticsPage,
              ),
          },
          {
            path: 'create',
            loadComponent: () =>
              import('./features/tours/pages/edit/tour-edit').then((m) => m.TourEdit),
          },
          {
            path: ':id',
            loadComponent: () =>
              import('./features/tours/pages/detail/tour-detail').then((m) => m.TourDetailPage),
          },
          {
            path: ':id/edit',
            loadComponent: () =>
              import('./features/tours/pages/edit/tour-edit').then((m) => m.TourEdit),
          },
        ],
      },
      {
        path: 'measurements',
        canActivate: [authGuard],
        loadComponent: () =>
          import('./features/measurements/pages/measurements/measurements').then(
            (m) => m.Measurements,
          ),
      },
      {
        path: 'statistics',
        canActivate: [authGuard],
        loadComponent: () =>
          import('./features/statistics/pages/statistics/statistics').then((m) => m.Statistics),
      },
      {
        path: 'statistics/records/climbs/:workoutType',
        canActivate: [authGuard],
        loadComponent: () =>
          import('./features/statistics/pages/climb-ranking/climb-ranking').then(
            (m) => m.ClimbRankingPage,
          ),
      },
      {
        path: 'statistics/records/:workoutType/:label',
        canActivate: [authGuard],
        loadComponent: () =>
          import('./features/statistics/pages/records-ranking/records-ranking').then(
            (m) => m.RecordsRankingPage,
          ),
      },
      {
        path: 'statistics/records',
        canActivate: [authGuard],
        loadComponent: () =>
          import('./features/statistics/pages/records/records').then((m) => m.StatisticsRecords),
      },
      {
        path: 'heatmap',
        canActivate: [authGuard],
        loadComponent: () =>
          import('./features/statistics/pages/heatmap/heatmap').then((m) => m.Heatmap),
      },
      {
        path: 'route-segments',
        children: [
          {
            path: '',
            loadComponent: () =>
              import('./features/route-segments/pages/list/route-segments').then(
                (m) => m.RouteSegments,
              ),
          },
          {
            path: 'create',
            canActivate: [authGuard],
            loadComponent: () =>
              import('./features/route-segments/pages/create/create-route-segment').then(
                (m) => m.CreateRouteSegmentPage,
              ),
          },
          {
            path: ':id',
            loadComponent: () =>
              import('./features/route-segments/pages/detail/route-segment-detail').then(
                (m) => m.RouteSegmentDetailPage,
              ),
          },
          {
            path: ':id/edit',
            loadComponent: () =>
              import('./features/route-segments/pages/edit/edit-route-segment').then(
                (m) => m.EditRouteSegment,
              ),
          },
        ],
      },
      {
        path: 'profile/settings',
        canActivate: [authGuard],
        loadComponent: () =>
          import('./features/profile/pages/profile/profile').then((m) => m.Profile),
        children: [
          {
            path: '',
            pathMatch: 'full',
            redirectTo: 'general',
          },
          {
            path: 'general',
            loadComponent: () =>
              import('./features/profile/pages/general/general').then((m) => m.ProfileGeneralPage),
          },
          {
            path: 'infos',
            loadComponent: () =>
              import('./features/profile/pages/infos/infos').then((m) => m.ProfileInfosPage),
          },
          {
            path: 'notifications',
            loadComponent: () =>
              import('./features/profile/pages/notifications/notifications').then(
                (m) => m.ProfileNotificationsPage,
              ),
          },
          {
            path: 'privacy',
            loadComponent: () =>
              import('./features/profile/pages/privacy/privacy').then((m) => m.ProfilePrivacyPage),
          },
          {
            path: 'followers',
            loadComponent: () =>
              import('./features/profile/pages/followers/followers').then(
                (m) => m.ProfileFollowersPage,
              ),
          },
          {
            path: 'apps',
            loadComponent: () =>
              import('./features/profile/pages/apps/apps').then((m) => m.ProfileAppsPage),
          },
        ],
      },
      {
        path: 'profile/:handle',
        loadComponent: () =>
          import('./features/profile/pages/user-profile/user-profile').then((m) => m.UserProfile),
      },
      {
        path: 'admin',
        loadComponent: () => import('./features/admin/pages/admin/admin').then((m) => m.Admin),
        canActivate: [adminGuard],
        children: [
          {
            path: '',
            pathMatch: 'full',
            redirectTo: 'overview',
          },
          {
            path: 'overview',
            loadComponent: () =>
              import('./features/admin/pages/overview/overview').then((m) => m.AdminOverviewPage),
          },
          {
            path: 'accounts',
            loadComponent: () =>
              import('./features/admin/pages/accounts/accounts').then((m) => m.AdminAccounts),
          },
          {
            path: 'oauth-clients',
            loadComponent: () =>
              import('./features/admin/pages/oauth-clients/oauth-clients').then(
                (m) => m.AdminOAuthClientsPage,
              ),
          },
          {
            path: 'federation',
            loadComponent: () =>
              import('./features/admin/pages/federation/federation').then(
                (m) => m.AdminFederationPage,
              ),
          },
          {
            path: 'security',
            loadComponent: () =>
              import('./features/admin/pages/security/security').then((m) => m.AdminSecurityPage),
          },
          {
            path: 'application-settings',
            loadComponent: () =>
              import('./features/admin/pages/application-settings/application-settings').then(
                (m) => m.AdminApplicationSettings,
              ),
          },
        ],
      },
      {
        path: 'admin/users/:id/edit',
        loadComponent: () =>
          import('./features/admin/pages/user-edit/user-edit').then((m) => m.UserEdit),
        canActivate: [adminGuard],
      },
      {
        path: 'equipment',
        canActivate: [authGuard],
        children: [
          {
            path: '',
            loadComponent: () =>
              import('./features/equipment/pages/list/equipment').then((m) => m.Equipment),
          },
          {
            path: 'create',
            loadComponent: () =>
              import('./features/equipment/pages/edit/equipment-edit').then((m) => m.EquipmentEdit),
          },
          {
            path: ':id',
            loadComponent: () =>
              import('./features/equipment/pages/detail/equipment-detail').then(
                (m) => m.EquipmentDetail,
              ),
          },
          {
            path: ':id/edit',
            loadComponent: () =>
              import('./features/equipment/pages/edit/equipment-edit').then((m) => m.EquipmentEdit),
          },
        ],
      },
    ],
  },
  { path: '**', redirectTo: '/feed' },
];
