import { ChangeDetectionStrategy, Component } from '@angular/core';
import { RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';

@Component({
  selector: 'app-admin',
  imports: [RouterOutlet, RouterLink, RouterLinkActive, TranslatePipe],
  templateUrl: './admin.html',
  styleUrl: './admin.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class Admin {
  public readonly navigationItems = [
    { label: 'Overview', route: '/admin/overview' },
    { label: 'Accounts', route: '/admin/accounts' },
    { label: 'OAuth Clients', route: '/admin/oauth-clients' },
    { label: 'Federation', route: '/admin/federation' },
    { label: 'Security', route: '/admin/security' },
    { label: 'Application settings', route: '/admin/application-settings' },
  ];
}
