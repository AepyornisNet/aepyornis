import {
  ChangeDetectionStrategy,
  Component,
  effect,
  inject,
  input,
  output,
  signal,
} from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { form, FormField, FormRoot, required } from '@angular/forms/signals';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { Tour, TourVisibility } from '../../../../core/types/tour';

export type TourFormData = {
  name: string;
  description: string;
  visibility: TourVisibility;
};

@Component({
  selector: 'app-tour-form',
  imports: [FormField, FormRoot, TranslatePipe],
  templateUrl: './tour-form.html',
  styleUrl: './tour-form.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class TourForm {
  private translate = inject(TranslateService);
  private readonly langChange = toSignal(this.translate.onLangChange);

  /** Optional tour model to prefill the form for editing */
  public readonly tour = input<Tour | null>(null);

  /** Whether a save operation is currently in progress */
  public readonly saving = input<boolean>(false);

  /** Label for the primary submit button */
  public readonly submitLabel = input<string>('');

  /** Form submit output emitting the TourFormData */
  public readonly formSubmit = output<TourFormData>();

  /** Cancel output emitted when the user clicks cancel */
  public readonly cancelClicked = output<void>();

  public readonly visibilityOptions: { value: TourVisibility; labelKey: string }[] = [
    { value: '', labelKey: 'Private' },
    { value: 'followers', labelKey: 'Followers' },
    { value: 'public', labelKey: 'Public' },
  ];

  // Signal model representing form state
  public readonly tourModel = signal<TourFormData>({
    name: '',
    description: '',
    visibility: '',
  });

  public readonly tourSignalForm = form(
    this.tourModel,
    (s) => {
      required(s.name);
    },
    {
      submission: {
        action: async () => {
          this.formSubmit.emit(this.tourModel());
          return undefined;
        },
      },
    },
  );

  public constructor() {
    effect(() => {
      this.langChange();
      const t = this.tour();
      if (t) {
        this.tourModel.set({
          name: t.name || '',
          description: t.description || '',
          visibility: t.visibility || '',
        });
      } else {
        this.tourModel.set({
          name: '',
          description: '',
          visibility: '',
        });
      }
    });
  }

  public updateVisibility(value: string): void {
    this.tourModel.update((prev) => ({
      ...prev,
      visibility: value as TourVisibility,
    }));
  }

  public onSubmit(event?: Event): void {
    if (event) {
      event.preventDefault();
    }
    if (this.saving() || this.tourSignalForm().invalid()) {
      return;
    }
    this.formSubmit.emit(this.tourModel());
  }

  public onCancel(): void {
    this.cancelClicked.emit();
  }
}
