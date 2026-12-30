import { Pipe, PipeTransform } from '@angular/core';
import { formatDate } from '../utils/formatters';

@Pipe({
  name: 'formatDate',
})
export class FormatDatePipe implements PipeTransform {
  public transform(value: string | undefined | null): string {
    return formatDate(value);
  }
}
