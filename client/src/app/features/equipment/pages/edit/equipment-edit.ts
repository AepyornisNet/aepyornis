import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  inject,
  OnInit,
  signal,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { firstValueFrom } from 'rxjs';
import { EquipmentApi } from '../../../../core/services/api';
import { Equipment } from '../../../../core/types/equipment';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import { EquipmentForm, EquipmentFormData } from '../../components/equipment-form/equipment-form';

@Component({
  selector: 'app-equipment-edit',
  imports: [AppIcon, TranslatePipe, EquipmentForm],
  templateUrl: './equipment-edit.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class EquipmentEdit implements OnInit {
  private api = inject(EquipmentApi);
  private route = inject(ActivatedRoute);
  private router = inject(Router);
  private translate = inject(TranslateService);
  private destroyRef = inject(DestroyRef);

  public readonly editMode = signal(false);
  public readonly equipmentId = signal<number | null>(null);
  public readonly equipment = signal<Equipment | null>(null);
  public readonly loading = signal(false);
  public readonly saving = signal(false);
  public readonly error = signal<string | null>(null);

  public ngOnInit(): void {
    this.route.paramMap.pipe(takeUntilDestroyed(this.destroyRef)).subscribe((params) => {
      const rawId = params.get('id');
      if (rawId) {
        const id = parseInt(rawId, 10);
        if (!Number.isNaN(id)) {
          this.editMode.set(true);
          this.equipmentId.set(id);
          this.loadEquipment(id);
          return;
        }
      }

      this.editMode.set(false);
      this.equipmentId.set(null);
      this.equipment.set(null);
      this.error.set(null);
    });
  }

  public async loadEquipment(id: number): Promise<void> {
    this.loading.set(true);
    this.error.set(null);

    try {
      const response = await firstValueFrom(this.api.getEquipmentById(id));
      if (response?.results) {
        this.equipment.set(response.results);
      }
    } catch (err) {
      console.error('Failed to load equipment:', err);
      this.error.set(this.translate.instant('Failed to load equipment. Please try again.'));
    } finally {
      this.loading.set(false);
    }
  }

  public async save(formData: EquipmentFormData): Promise<void> {
    if (this.saving()) {
      return;
    }

    this.saving.set(true);
    this.error.set(null);

    try {
      const id = this.equipmentId();
      if (this.editMode() && id !== null) {
        await firstValueFrom(this.api.updateEquipment(id, formData));
        this.router.navigate(['/equipment', id]);
      } else {
        const response = await firstValueFrom(this.api.createEquipment(formData));
        const createdId = response?.results?.id;
        if (createdId) {
          this.router.navigate(['/equipment', createdId]);
        } else {
          this.router.navigate(['/equipment']);
        }
      }
    } catch (err) {
      console.error(`Failed to ${this.editMode() ? 'update' : 'create'} equipment:`, err);
      this.error.set(
        this.editMode()
          ? this.translate.instant('Failed to update equipment. Please try again.')
          : this.translate.instant('Failed to create equipment. Please try again.'),
      );
      this.saving.set(false);
    }
  }

  public cancel(): void {
    const id = this.equipmentId();
    if (this.editMode() && id !== null) {
      this.router.navigate(['/equipment', id]);
    } else {
      this.router.navigate(['/equipment']);
    }
  }
}
