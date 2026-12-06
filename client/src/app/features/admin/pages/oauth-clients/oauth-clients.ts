import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { TranslatePipe } from '@ngx-translate/core';
import { firstValueFrom } from 'rxjs';
import { Api } from '../../../../core/services/api';
import { AdminOAuthClient } from '../../../../core/types/user';

@Component({
  selector: 'app-admin-oauth-clients',
  imports: [DatePipe, TranslatePipe],
  templateUrl: './oauth-clients.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AdminOAuthClientsPage implements OnInit {
  private api = inject(Api);

  public readonly clients = signal<AdminOAuthClient[]>([]);
  public readonly loading = signal(true);
  public readonly deletingId = signal<string | null>(null);
  public readonly error = signal<string | null>(null);

  public ngOnInit(): void {
    void this.loadClients();
  }

  public async loadClients(): Promise<void> {
    this.loading.set(true);
    this.error.set(null);

    try {
      const res = await firstValueFrom(this.api.getAdminOAuthClients());
      this.clients.set(res?.results ?? []);
    } catch (err) {
      this.error.set(
        'Failed to load OAuth clients: ' + (err instanceof Error ? err.message : String(err)),
      );
    } finally {
      this.loading.set(false);
    }
  }

  public async deleteClient(clientId: string): Promise<void> {
    this.deletingId.set(clientId);
    this.error.set(null);

    try {
      await firstValueFrom(this.api.deleteAdminOAuthClient(clientId));
      this.clients.update((list) => list.filter((c) => c.client_id !== clientId));
    } catch (err) {
      this.error.set(
        'Failed to delete OAuth client: ' + (err instanceof Error ? err.message : String(err)),
      );
    } finally {
      this.deletingId.set(null);
    }
  }
}
