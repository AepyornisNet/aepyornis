import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';
import { AppConfig } from '../../../core/services/app-config';
import { PwaUpdateService } from '../../../core/services/pwa-update';
import { _, TranslatePipe } from '@ngx-translate/core';
import { RouterLink } from '@angular/router';

@Component({
  selector: 'app-footer',
  imports: [TranslatePipe, RouterLink],
  templateUrl: './footer.html',
  styleUrl: './footer.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class Footer {
  private appConfig = inject(AppConfig);
  protected readonly pwaUpdate = inject(PwaUpdateService);

  public readonly version = computed(() => this.appConfig.getVersion());
  public readonly versionSha = computed(() => this.appConfig.getVersionSha());
  public readonly hasLegalNotice = computed(
    () => this.appConfig.getLegalNoticeLanguages().length > 0,
  );
  public readonly hasPrivacy = computed(() => this.appConfig.getPrivacyLanguages().length > 0);
  public readonly updateButtonLabel = computed(() => {
    if (this.pwaUpdate.checking()) {
      return _('Checking...');
    }
    if (this.pwaUpdate.updateAvailable()) {
      return _('Update available');
    }
    switch (this.pwaUpdate.checkResult()) {
      case 'up-to-date':
        return _('Up to date');
      case 'error':
        return _('Update check failed');
      default:
        return _('Check for updates');
    }
  });

  public onUpdateClick(): void {
    if (this.pwaUpdate.updateAvailable()) {
      void this.pwaUpdate.activateAndReload();
      return;
    }
    void this.pwaUpdate.checkForUpdate();
  }
}
