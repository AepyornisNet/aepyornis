import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
  input,
  output,
  signal,
} from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { form, FormField, FormRoot, required } from '@angular/forms/signals';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import { Equipment } from '../../../../core/types/equipment';
import { hasIcon } from '../../../../core/types/icon-map';
import { WORKOUT_TYPES, WorkoutTypeConfig } from '../../../../core/types/workout-types';

export type EquipmentFormData = {
  name: string;
  description: string;
  notes: string;
  active: boolean;
  default_for: string[];
};

export type WorkoutTypeOption = WorkoutTypeConfig & {
  label: string;
  hasIcon: boolean;
};

@Component({
  selector: 'app-equipment-form',
  imports: [AppIcon, FormField, FormRoot, TranslatePipe],
  templateUrl: './equipment-form.html',
  styleUrl: './equipment-form.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class EquipmentForm {
  private translate = inject(TranslateService);
  private readonly langChange = toSignal(this.translate.onLangChange);

  /** Optional equipment model to prefill the form for editing */
  public readonly equipment = input<Equipment | null>(null);

  /** Whether a save operation is currently in progress */
  public readonly saving = input<boolean>(false);

  /** Label for the primary submit button */
  public readonly submitLabel = input<string>('');

  /** Form submit output emitting the EquipmentFormData */
  public readonly formSubmit = output<EquipmentFormData>();

  /** Cancel output emitted when the user clicks cancel */
  public readonly cancelClicked = output<void>();

  public readonly defaultForQuery = signal<string>('');

  public readonly workoutTypeOptions = computed<WorkoutTypeOption[]>(() => {
    this.langChange();
    return WORKOUT_TYPES.map((type) => ({
      ...type,
      label: this.translate.instant(type.name),
      hasIcon: hasIcon(type.value),
    })).sort((a, b) => a.label.localeCompare(b.label));
  });

  public readonly filteredWorkoutTypes = computed<WorkoutTypeOption[]>(() => {
    const query = this.defaultForQuery().trim().toLowerCase();
    const options = this.workoutTypeOptions();
    if (!query) {
      return options;
    }
    return options.filter(
      (type) =>
        type.label.toLowerCase().includes(query) ||
        type.value.toLowerCase().includes(query) ||
        type.name.toLowerCase().includes(query),
    );
  });

  public readonly selectedDefaultForOptions = computed<WorkoutTypeOption[]>(() => {
    const selected = new Set(this.equipmentModel().default_for);
    if (selected.size === 0) {
      return [];
    }
    return this.workoutTypeOptions().filter((type) => selected.has(type.value));
  });

  public readonly selectedCount = computed(() => this.equipmentModel().default_for.length);

  // Signal model representing form state
  public readonly equipmentModel = signal<EquipmentFormData>({
    name: '',
    description: '',
    notes: '',
    active: true,
    default_for: [],
  });

  public readonly equipmentSignalForm = form(
    this.equipmentModel,
    (s) => {
      required(s.name);
    },
    {
      submission: {
        action: async () => {
          this.formSubmit.emit(this.equipmentModel());
          return undefined;
        },
      },
    },
  );

  public constructor() {
    effect(() => {
      const eq = this.equipment();
      if (eq) {
        this.equipmentModel.set({
          name: eq.name || '',
          description: eq.description || '',
          notes: eq.notes || '',
          active: eq.active ?? true,
          default_for: eq.default_for ? [...eq.default_for] : [],
        });
      } else {
        this.equipmentModel.set({
          name: '',
          description: '',
          notes: '',
          active: true,
          default_for: [],
        });
      }
    });
  }

  public isDefaultForSelected(value: string): boolean {
    return this.equipmentModel().default_for.includes(value);
  }

  public toggleDefaultFor(value: string): void {
    this.equipmentModel.update((prev) => {
      const next = new Set(prev.default_for);
      if (next.has(value)) {
        next.delete(value);
      } else {
        next.add(value);
      }
      return { ...prev, default_for: Array.from(next) };
    });
  }

  public removeDefaultFor(value: string): void {
    this.equipmentModel.update((prev) => ({
      ...prev,
      default_for: prev.default_for.filter((item) => item !== value),
    }));
  }

  public clearDefaultFor(): void {
    this.equipmentModel.update((prev) => ({
      ...prev,
      default_for: [],
    }));
  }

  public updateDefaultForQuery(event: Event): void {
    const target = event.target as HTMLInputElement;
    this.defaultForQuery.set(target.value);
  }

  public clearDefaultForQuery(): void {
    this.defaultForQuery.set('');
  }

  public onSubmit(event?: Event): void {
    if (event) {
      event.preventDefault();
    }
    if (this.saving() || this.equipmentSignalForm().invalid()) {
      return;
    }
    this.formSubmit.emit(this.equipmentModel());
  }

  public onCancel(): void {
    this.cancelClicked.emit();
  }
}
