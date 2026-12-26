import { Injectable, Pipe, PipeTransform } from '@angular/core';
import { formatDate } from '../utils/formatters';

@Injectable({
  providedIn: 'root',
})
@Pipe({
  name: 'formatDate',
})
export class FormatDatePipe implements PipeTransform {
  public transform(value: string | undefined | null): string {
    return formatDate(value);
  }
}
