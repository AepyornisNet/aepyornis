import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';
import { Avatar } from '../../../../core/components/avatar/avatar';
import { ProfileStore } from '../../services/profile-store';

@Component({
  selector: 'app-profile-followers',
  imports: [FormsModule, RouterLink, TranslatePipe, Avatar],
  templateUrl: './followers.html',
  styleUrl: './followers.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ProfileFollowersPage {
  protected store = inject(ProfileStore);
  protected readonly activeTab = signal<'requests' | 'followers' | 'following' | 'blocks'>(
    'requests',
  );
  protected readonly blockHandle = signal('');
  protected readonly blockType = signal<'block' | 'mute'>('block');

  protected async submitBlock(): Promise<void> {
    const handle = this.blockHandle().trim();
    if (!handle) {
      return;
    }
    await this.store.createBlock({ handle, block_type: this.blockType() });
    this.blockHandle.set('');
  }
}
