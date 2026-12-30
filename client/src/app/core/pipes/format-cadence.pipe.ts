import { Injectable, Pipe, PipeTransform } from '@angular/core';
import { formatCadence } from '../utils/formatters';

@Injectable({
  providedIn: 'root',
})
@Pipe({
  name: 'formatCadence',
})
export class FormatCadencePipe implements PipeTransform {
  public transform(
    value: number | null | undefined,
    workoutType?: string | null | undefined,
  ): string {
    return formatCadence(value, workoutType);
  }
}
