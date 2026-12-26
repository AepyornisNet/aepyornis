import { ChangeDetectionStrategy, Component } from '@angular/core';
import { RouterLink, RouterLinkActive } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';

@Component({
  selector: 'app-statistics-nav',
  standalone: true,
  imports: [RouterLink, RouterLinkActive, TranslatePipe, AppIcon],
  templateUrl: './statistics-nav.html',
  styleUrl: './statistics-nav.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class StatisticsNav {}
