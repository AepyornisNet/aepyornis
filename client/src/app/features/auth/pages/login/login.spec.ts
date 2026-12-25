import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { provideZonelessChangeDetection } from '@angular/core';
import { provideHttpClient, withXhr } from '@angular/common/http';
import { provideIcons } from '@ng-icons/core';
import { faSolidEye, faSolidEyeSlash } from '@ng-icons/font-awesome/solid';

import { Login } from './login';

describe('Login', () => {
  let component: Login;
  let fixture: ComponentFixture<Login>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [Login],
      providers: [
        provideZonelessChangeDetection(),
        provideRouter([]),
        provideHttpClient(withXhr()),
        provideIcons({ faSolidEye, faSolidEyeSlash }),
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(Login);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  it('should create', () => {
    expect(component).toBeTruthy();
  });

  it('should default to signin tab and clear errors when switching tabs', () => {
    expect(component.activeTab()).toBe('signin');
    component.errorMessage.set('Some error');
    component.setTab('register');
    expect(component.activeTab()).toBe('register');
    expect(component.errorMessage()).toBeNull();
  });

  it('should toggle password visibility signals', () => {
    expect(component.showLoginPassword()).toBeFalse();
    component.showLoginPassword.set(true);
    expect(component.showLoginPassword()).toBeTrue();
  });
});
