import { Injectable, Pipe, PipeTransform } from '@angular/core';
import { formatDuration } from '../utils/formatters';

@Injectable({
  providedIn: 'root',
})
@Pipe({
  name: 'formatDuration',
})
export class FormatDurationPipe implements PipeTransform {
  public transform(value: number | undefined | null): string {
    return formatDuration(value);
  }
}
