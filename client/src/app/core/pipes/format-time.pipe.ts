import { Pipe, PipeTransform } from '@angular/core';
import { formatTime } from '../utils/formatters';

@Pipe({
  name: 'formatTime',
})
export class FormatTimePipe implements PipeTransform {
  public transform(value: string | undefined | null): string {
    return formatTime(value);
  }
}
