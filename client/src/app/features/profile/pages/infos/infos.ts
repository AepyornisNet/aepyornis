import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { FormField, FormRoot } from '@angular/forms/signals';
import { TranslatePipe } from '@ngx-translate/core';
import { Avatar } from '../../../../core/components/avatar/avatar';
import { ProfileStore } from '../../services/profile-store';

@Component({
  selector: 'app-profile-infos',
  imports: [FormField, FormRoot, TranslatePipe, Avatar],
  templateUrl: './infos.html',
  styleUrl: './infos.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ProfileInfosPage {
  protected store = inject(ProfileStore);

  protected async onAvatarSelected(event: Event): Promise<void> {
    const input = event.target as HTMLInputElement | null;
    const file = input?.files?.[0];
    if (!file) {
      return;
    }
    await this.store.uploadAvatar(file);
    if (input) {
      input.value = '';
    }
  }
}
