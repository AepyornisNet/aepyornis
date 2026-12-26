import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  inject,
  OnInit,
  signal,
  TemplateRef,
  viewChild,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';

import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { NgbModal, NgbModalRef } from '@ng-bootstrap/ng-bootstrap';
import { EquipmentApi } from '../../../../core/services/api';
import { Equipment } from '../../../../core/types/equipment';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { WORKOUT_TYPES } from '../../../../core/types/workout-types';
import { getSportLabel } from '../../../../core/i18n/sport-labels';

import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import { FormatDatePipe } from '../../../../core/pipes/format-date.pipe';
import { FormatDistancePipe } from '../../../../core/pipes/format-distance.pipe';
import { FormatDurationPipe } from '../../../../core/pipes/format-duration.pipe';
import { hasIcon } from '../../../../core/types/icon-map';

@Component({
  selector: 'app-equipment-detail',
  imports: [
    AppIcon,
    FormatDatePipe,
    FormatDistancePipe,
    FormatDurationPipe,
    RouterLink,
    TranslatePipe,
  ],
  templateUrl: './equipment-detail.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class EquipmentDetail implements OnInit {
  private api = inject(EquipmentApi);
  private route = inject(ActivatedRoute);
  private router = inject(Router);
  private modalService = inject(NgbModal);
  private destroyRef = inject(DestroyRef);
  private translate = inject(TranslateService);

  public readonly deleteModalTemplate = viewChild<TemplateRef<unknown>>('deleteModal');
  private activeModalRef?: NgbModalRef;

  public readonly equipment = signal<Equipment | null>(null);
  public readonly loading = signal(true);
  public readonly error = signal<string | null>(null);

  public readonly workoutTypes = WORKOUT_TYPES;
  public readonly sportLabel = getSportLabel;
  public readonly hasIcon = hasIcon;

  public ngOnInit(): void {
    this.route.params.pipe(takeUntilDestroyed(this.destroyRef)).subscribe((params) => {
      const id = parseInt(params['id']);
      if (id) {
        this.loadEquipment(id);
      }
    });
  }

  public async loadEquipment(id: number): Promise<void> {
    this.loading.set(true);
    this.error.set(null);

    try {
      const response = await firstValueFrom(this.api.getEquipmentById(id));

      if (response) {
        this.equipment.set(response.results);
      }
    } catch (err) {
      console.error('Failed to load equipment:', err);
      this.error.set(this.translate.instant('Failed to load equipment. Please try again.'));
    } finally {
      this.loading.set(false);
    }
  }

  public openDeleteModal(): void {
    const template = this.deleteModalTemplate();
    if (template) {
      this.activeModalRef = this.modalService.open(template, { centered: true });
    }
  }

  public closeDeleteModal(): void {
    this.activeModalRef?.dismiss();
  }

  public async deleteEquipment(): Promise<void> {
    const eq = this.equipment();
    if (!eq) {
      return;
    }

    try {
      await firstValueFrom(this.api.deleteEquipment(eq.id));
      this.activeModalRef?.close();
      this.router.navigate(['/equipment']);
    } catch (err) {
      console.error('Failed to delete equipment:', err);
      this.error.set(this.translate.instant('Failed to delete equipment. Please try again.'));
      this.activeModalRef?.dismiss();
    }
  }
}
