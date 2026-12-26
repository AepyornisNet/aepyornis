import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { form, FormField, FormRoot } from '@angular/forms/signals';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { firstValueFrom } from 'rxjs';
import { Api } from '../../../../core/services/api';
import { AppConfig } from '../../../../core/types/user';
import { createTimedMessage } from '../../../../core/utils/feedback';

@Component({
  selector: 'app-admin-application-settings',
  imports: [FormField, FormRoot, RouterLink, TranslatePipe],
  templateUrl: './application-settings.html',
  styleUrl: './application-settings.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AdminApplicationSettings implements OnInit {
  private api = inject(Api);
  private translate = inject(TranslateService);

  private readonly successFeedback = createTimedMessage(3000);

  public readonly loading = signal(true);
  public readonly savingConfig = signal(false);
  public readonly error = signal<string | null>(null);
  public readonly successMessage = this.successFeedback.value;

  public readonly configModel = signal({
    registration_disabled: false,
    socials_disabled: false,
    fediverse_login_enabled: false,
    auto_activate_users: false,
  });

  public readonly configForm = form(this.configModel, {
    submission: {
      action: () => this.saveConfig(),
    },
  });

  public ngOnInit(): void {
    this.loadConfig();
  }

  public async loadConfig(): Promise<void> {
    this.loading.set(true);
    this.error.set(null);

    try {
      const appInfoResponse = await firstValueFrom(this.api.getAppInfo());
      if (appInfoResponse?.results) {
        this.configModel.set({
          registration_disabled: Boolean(appInfoResponse.results.registration_disabled),
          socials_disabled: Boolean(appInfoResponse.results.socials_disabled),
          fediverse_login_enabled: Boolean(appInfoResponse.results.fediverse_login_enabled),
          auto_activate_users: Boolean(appInfoResponse.results.auto_activate_users),
        });
      }
    } catch (err) {
      this.error.set(
        this.translate.instant('Failed to load settings: {{message}}', {
          message: err instanceof Error ? err.message : String(err),
        }),
      );
    } finally {
      this.loading.set(false);
    }
  }

  public async saveConfig(): Promise<void> {
    if (this.configForm().invalid()) {
      return;
    }

    this.savingConfig.set(true);
    this.error.set(null);
    this.successFeedback.clear();

    try {
      const config: AppConfig = this.configModel() as AppConfig;
      const response = await firstValueFrom(this.api.updateAppConfig(config));
      if (response?.results) {
        this.configModel.set({
          registration_disabled: Boolean(response.results.registration_disabled),
          socials_disabled: Boolean(response.results.socials_disabled),
          fediverse_login_enabled: Boolean(response.results.fediverse_login_enabled),
          auto_activate_users: Boolean(response.results.auto_activate_users),
        });
        this.successFeedback.show(this.translate.instant('Settings saved successfully'));
      }
    } catch (err) {
      this.error.set(
        this.translate.instant('Failed to save config: {{message}}', {
          message: err instanceof Error ? err.message : String(err),
        }),
      );
    } finally {
      this.savingConfig.set(false);
    }
  }
}
