import {
  AfterViewInit,
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  ElementRef,
  input,
  OnDestroy,
  signal,
  viewChild,
} from '@angular/core';
import { RouterLink } from '@angular/router';
import {
  Chart,
  LinearScale,
  LineController,
  LineElement,
  PointElement,
  TimeScale,
  Tooltip,
} from 'chart.js';
import 'chartjs-adapter-date-fns';
import { _, TranslatePipe } from '@ngx-translate/core';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import { Measurement } from '../../../../core/types/measurement';
import { UserPreferredUnits } from '../../../../core/types/user';

Chart.register(LineController, LineElement, PointElement, TimeScale, LinearScale, Tooltip);

type MeasurementMetric = 'weight' | 'resting_heart_rate' | 'ftp';

@Component({
  selector: 'app-measurements-trend-card',
  imports: [AppIcon, RouterLink, TranslatePipe],
  template: `
    <section class="app-surface app-section h-100">
      <div class="app-section-head">
        <span class="app-eyebrow">
          <app-icon name="scale" size="14" />
          <span>{{ 'Body & Fitness' | translate }}</span>
        </span>
        <div class="d-inline-flex align-items-center gap-2 flex-wrap">
          <div class="app-segmented-nav app-segmented-sm">
            @for (opt of availableMetrics(); track opt.key) {
              <button
                class="app-seg-item"
                type="button"
                [class.active]="activeMetric() === opt.key"
                (click)="selectedMetric.set(opt.key)"
              >
                {{ opt.label | translate }}
              </button>
            }
          </div>
          <a class="app-btn app-btn-ghost app-btn-sm" routerLink="/measurements">
            {{ 'Details' | translate }}
          </a>
        </div>
      </div>
      <div style="position: relative; height: 220px; width: 100%">
        <canvas #chartCanvas></canvas>
      </div>
    </section>
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class MeasurementsTrendCard implements AfterViewInit, OnDestroy {
  private readonly chartCanvas = viewChild<ElementRef<HTMLCanvasElement>>('chartCanvas');

  public readonly measurements = input.required<Measurement[]>();
  public readonly preferredUnits = input<UserPreferredUnits>();

  public readonly selectedMetric = signal<MeasurementMetric>('weight');

  public readonly availableMetrics = computed<{ key: MeasurementMetric; label: string }[]>(() => {
    const items = this.measurements();
    const out: { key: MeasurementMetric; label: string }[] = [];
    if (items.some((m) => typeof m.weight === 'number' && m.weight > 0)) {
      out.push({ key: 'weight', label: _('Weight') });
    }
    if (items.some((m) => typeof m.resting_heart_rate === 'number' && m.resting_heart_rate > 0)) {
      out.push({ key: 'resting_heart_rate', label: _('Resting HR') });
    }
    if (items.some((m) => typeof m.ftp === 'number' && m.ftp > 0)) {
      out.push({ key: 'ftp', label: _('FTP') });
    }
    return out;
  });

  public readonly activeMetric = computed<MeasurementMetric>(() => {
    const available = this.availableMetrics();
    const current = this.selectedMetric();
    if (available.some((m) => m.key === current)) {
      return current;
    }
    return available[0]?.key ?? 'weight';
  });

  private chart?: Chart<'line', { x: number; y: number }[]>;

  public constructor() {
    effect(() => {
      this.measurements();
      this.activeMetric();
      this.preferredUnits();
      if (this.chart) {
        this.updateChart();
      }
    });
  }

  public ngAfterViewInit(): void {
    const ctx = this.chartCanvas()?.nativeElement.getContext('2d');
    if (!ctx) {
      return;
    }

    this.chart = new Chart(ctx, {
      type: 'line',
      data: {
        datasets: [
          {
            data: [],
            borderColor: '#10b981',
            backgroundColor: 'rgba(16, 185, 129, 0.14)',
            pointBackgroundColor: '#10b981',
            pointRadius: 3,
            borderWidth: 2,
            tension: 0.3,
          },
        ],
      },
      options: {
        responsive: true,
        maintainAspectRatio: false,
        plugins: {
          legend: { display: false },
          tooltip: {
            callbacks: {
              label: (ctxItem): string => this.formatValue(ctxItem.parsed.y ?? 0),
            },
          },
        },
        scales: {
          x: { type: 'time', grid: { display: false } },
          y: {
            beginAtZero: false,
            ticks: {
              callback: (v): string => this.formatValue(Number(v)),
            },
          },
        },
      },
    });
    this.updateChart();
  }

  public ngOnDestroy(): void {
    this.chart?.destroy();
  }

  private updateChart(): void {
    if (!this.chart) {
      return;
    }
    const key = this.activeMetric();
    const points = this.measurements()
      .map((m) => ({ x: new Date(m.date).getTime(), y: Number(m[key] ?? 0) }))
      .filter((pt) => Number.isFinite(pt.x) && pt.y > 0)
      .sort((a, b) => a.x - b.x);

    this.chart.data.datasets[0].data = points;
    this.chart.update();
  }

  private formatValue(val: number): string {
    const key = this.activeMetric();
    if (key === 'resting_heart_rate') {
      return `${Math.round(val)} bpm`;
    }
    if (key === 'ftp') {
      return `${Math.round(val)} W`;
    }
    return `${val.toFixed(1)} ${this.preferredUnits()?.weight ?? 'kg'}`;
  }
}
