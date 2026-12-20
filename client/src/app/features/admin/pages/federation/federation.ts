import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { firstValueFrom } from 'rxjs';
import { Api } from '../../../../core/services/api';
import {
  AdminAPDelivery,
  AdminDomainBlock,
  AdminFederatedInstance,
  AdminFederationOverview,
  AdminInboxEvent,
} from '../../../../core/types/user';

@Component({
  selector: 'app-admin-federation',
  imports: [DatePipe, FormsModule, TranslatePipe],
  templateUrl: './federation.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AdminFederationPage implements OnInit {
  private api = inject(Api);
  private translate = inject(TranslateService);

  public readonly activeTab = signal<'overview' | 'instances' | 'deliveries' | 'inbox'>('overview');
  public readonly loading = signal(true);
  public readonly error = signal<string | null>(null);
  public readonly successMessage = signal<string | null>(null);

  public readonly overview = signal<AdminFederationOverview | null>(null);
  public readonly apEnabled = signal(true);
  public readonly authorizedFetch = signal(false);
  public readonly allowlistMode = signal(false);
  public readonly instanceName = signal('');
  public readonly instanceDescription = signal('');
  public readonly savingConfig = signal(false);

  public readonly domainBlocks = signal<AdminDomainBlock[]>([]);
  public readonly instances = signal<AdminFederatedInstance[]>([]);
  public readonly instancesSearch = signal('');
  public readonly newBlockDomain = signal('');
  public readonly newBlockPolicy = signal<'suspend' | 'silence' | 'reject_media' | 'allow'>(
    'suspend',
  );
  public readonly newBlockPublicComment = signal('');
  public readonly newBlockPrivateComment = signal('');

  public readonly deliveries = signal<AdminAPDelivery[]>([]);
  public readonly deliveryStatus = signal('');
  public readonly deliveryDomain = signal('');

  public readonly inboxEvents = signal<AdminInboxEvent[]>([]);
  public readonly inboxStatus = signal('');
  public readonly inboxDomain = signal('');

  public ngOnInit(): void {
    void this.loadAll();
  }

  public async loadAll(): Promise<void> {
    this.loading.set(true);
    this.error.set(null);
    try {
      const [ov, blocks, insts, dels, inbox] = await Promise.all([
        firstValueFrom(this.api.getAdminFederationOverview()),
        firstValueFrom(this.api.getAdminDomainBlocks()),
        firstValueFrom(this.api.getAdminFederationInstances({ page: 1, per_page: 50 })),
        firstValueFrom(this.api.getAdminDeliveries({ page: 1, per_page: 50 })),
        firstValueFrom(this.api.getAdminInboxEvents({ page: 1, per_page: 50 })),
      ]);
      if (ov?.results) {
        this.overview.set(ov.results);
        this.apEnabled.set(ov.results.activity_pub_enabled);
        this.authorizedFetch.set(ov.results.activity_pub_authorized_fetch);
        this.allowlistMode.set(ov.results.activity_pub_allowlist_mode);
        this.instanceName.set(ov.results.instance_name || '');
        this.instanceDescription.set(ov.results.instance_description || '');
      }
      this.domainBlocks.set(blocks?.results ?? []);
      this.instances.set(insts?.results ?? []);
      this.deliveries.set(dels?.results ?? []);
      this.inboxEvents.set(inbox?.results ?? []);
    } catch (err) {
      this.error.set(err instanceof Error ? err.message : String(err));
    } finally {
      this.loading.set(false);
    }
  }

  public async saveConfig(): Promise<void> {
    this.savingConfig.set(true);
    this.error.set(null);
    this.successMessage.set(null);
    try {
      const current = await firstValueFrom(this.api.getAppInfo());
      await firstValueFrom(
        this.api.updateAppConfig({
          registration_disabled: current?.results?.registration_disabled ?? false,
          socials_disabled: current?.results?.socials_disabled ?? false,
          fediverse_login_enabled: current?.results?.fediverse_login_enabled ?? false,
          auto_activate_users: current?.results?.auto_activate_users ?? false,
          activity_pub_enabled: this.apEnabled(),
          activity_pub_authorized_fetch: this.authorizedFetch(),
          activity_pub_allowlist_mode: this.allowlistMode(),
          instance_name: this.instanceName(),
          instance_description: this.instanceDescription(),
        } as never),
      );
      this.successMessage.set(this.translate.instant('Federation settings saved'));
      await this.loadAll();
    } catch (err) {
      this.error.set(err instanceof Error ? err.message : String(err));
    } finally {
      this.savingConfig.set(false);
    }
  }

  public async createDomainBlock(): Promise<void> {
    const domain = this.newBlockDomain().trim();
    if (!domain) {
      return;
    }
    this.error.set(null);
    try {
      await firstValueFrom(
        this.api.createAdminDomainBlock({
          domain,
          policy: this.newBlockPolicy(),
          public_comment: this.newBlockPublicComment(),
          private_comment: this.newBlockPrivateComment(),
        }),
      );
      this.newBlockDomain.set('');
      this.newBlockPublicComment.set('');
      this.newBlockPrivateComment.set('');
      await this.loadInstancesAndBlocks();
    } catch (err) {
      this.error.set(err instanceof Error ? err.message : String(err));
    }
  }

  public async quickModerateInstance(domain: string, policy: 'suspend' | 'silence'): Promise<void> {
    this.error.set(null);
    try {
      await firstValueFrom(this.api.createAdminDomainBlock({ domain, policy }));
      await this.loadInstancesAndBlocks();
    } catch (err) {
      this.error.set(err instanceof Error ? err.message : String(err));
    }
  }

  public async deleteDomainBlock(id: number): Promise<void> {
    this.error.set(null);
    try {
      await firstValueFrom(this.api.deleteAdminDomainBlock(id));
      await this.loadInstancesAndBlocks();
    } catch (err) {
      this.error.set(err instanceof Error ? err.message : String(err));
    }
  }

  public async loadInstancesAndBlocks(): Promise<void> {
    const [blocks, insts] = await Promise.all([
      firstValueFrom(this.api.getAdminDomainBlocks()),
      firstValueFrom(
        this.api.getAdminFederationInstances({
          page: 1,
          per_page: 50,
          q: this.instancesSearch() || undefined,
        }),
      ),
    ]);
    this.domainBlocks.set(blocks?.results ?? []);
    this.instances.set(insts?.results ?? []);
  }

  public async loadDeliveries(): Promise<void> {
    const resp = await firstValueFrom(
      this.api.getAdminDeliveries({
        page: 1,
        per_page: 50,
        status: this.deliveryStatus() || undefined,
        domain: this.deliveryDomain() || undefined,
      }),
    );
    this.deliveries.set(resp?.results ?? []);
  }

  public async retryDelivery(id: number): Promise<void> {
    await firstValueFrom(this.api.retryAdminDelivery(id));
    await this.loadDeliveries();
  }

  public async retryAllFailed(): Promise<void> {
    const resp = await firstValueFrom(this.api.retryAllFailedAdminDeliveries());
    this.successMessage.set(
      this.translate.instant('Requeued {{count}} deliveries', {
        count: resp?.results?.requeued_count ?? 0,
      }),
    );
    await this.loadDeliveries();
  }

  public async purgeDeadLetter(): Promise<void> {
    const resp = await firstValueFrom(this.api.purgeDeadLetterAdminDeliveries());
    this.successMessage.set(
      this.translate.instant('Purged {{count}} dead-letter deliveries', {
        count: resp?.results?.deleted_count ?? 0,
      }),
    );
    await this.loadDeliveries();
  }

  public async loadInboxEvents(): Promise<void> {
    const resp = await firstValueFrom(
      this.api.getAdminInboxEvents({
        page: 1,
        per_page: 50,
        status: this.inboxStatus() || undefined,
        domain: this.inboxDomain() || undefined,
      }),
    );
    this.inboxEvents.set(resp?.results ?? []);
  }
}
