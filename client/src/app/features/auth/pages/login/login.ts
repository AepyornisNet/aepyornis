import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  effect,
  inject,
  OnInit,
  signal,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { _, TranslatePipe, TranslateService } from '@ngx-translate/core';
import {
  email,
  form,
  FormField,
  FormRoot,
  minLength,
  required,
  validate,
} from '@angular/forms/signals';
import { HttpErrorResponse } from '@angular/common/http';
import { ActivatedRoute, Router } from '@angular/router';
import { User } from '../../../../core/services/user';
import { AppConfig } from '../../../../core/services/app-config';
import { Api } from '../../../../core/services/api';
import { PublicLayout } from '../../../../layouts/public-layout/public-layout';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';

export type AuthTab = 'signin' | 'register';

@Component({
  selector: 'app-login',
  imports: [AppIcon, FormField, FormRoot, PublicLayout, TranslatePipe],
  templateUrl: './login.html',
  styleUrl: './login.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class Login implements OnInit {
  private userService = inject(User);
  private appConfig = inject(AppConfig);
  private api = inject(Api);
  private route = inject(ActivatedRoute);
  private router = inject(Router);
  private translate = inject(TranslateService);

  public readonly activeTab = signal<AuthTab>('signin');
  public readonly showLoginPassword = signal(false);
  public readonly showRegisterPassword = signal(false);
  public readonly showConfirmPassword = signal(false);

  // Login form
  public readonly loginModel = signal({
    email: '',
    password: '',
  });

  public readonly loginSignalForm = form(
    this.loginModel,
    (s) => {
      required(s.email);
      email(s.email);
      required(s.password);
    },
    {
      submission: {
        action: async () => {
          this.onSubmit();
        },
      },
    },
  );

  public readonly errorMessage = signal<string | null>(null);
  public readonly infoMessage = signal<string | null>(null);
  public readonly loginSubmitting = signal(false);
  public readonly returnUrl = signal('/feed');

  // Fediverse form
  public readonly fediverseModel = signal({
    handleOrDomain: '',
  });
  public readonly fediverseSignalForm = form(
    this.fediverseModel,
    (s) => {
      required(s.handleOrDomain);
    },
    {
      submission: {
        action: async () => {
          this.onFediverseSubmit();
        },
      },
    },
  );
  public readonly fediverseSubmitting = signal(false);

  // Register form
  public readonly registerModel = signal({
    username: '',
    email: '',
    password: '',
    confirmPassword: '',
  });

  public readonly registerSignalForm = form(
    this.registerModel,
    (s) => {
      required(s.username);
      required(s.email);
      email(s.email);
      required(s.password);
      minLength(s.password, 8);
      required(s.confirmPassword);
      validate(s.confirmPassword, ({ valueOf, value }) => {
        if (!value() || !valueOf(s.password)) {
          return undefined;
        }
        return value() === valueOf(s.password)
          ? undefined
          : {
              kind: 'passwordMismatch',
              message: this.translate.instant('Passwords do not match'),
            };
      });
    },
    {
      submission: {
        action: async () => {
          this.onRegister();
        },
      },
    },
  );

  public readonly registerErrorMessage = signal<string | null>(null);
  public readonly registerSuccessMessage = signal<string | null>(null);
  public readonly registerSubmitting = signal(false);

  public get isRegistrationDisabled(): boolean {
    return this.appConfig.isRegistrationDisabled();
  }

  public get isFediverseLoginEnabled(): boolean {
    return this.appConfig.isFediverseLoginEnabled();
  }

  public get isAutoActivateUsers(): boolean {
    return this.appConfig.isAutoActivateUsers();
  }

  public get instanceName(): string {
    return this.appConfig.getInstanceName();
  }

  public get instanceDescription(): string {
    return this.appConfig.getInstanceDescription();
  }

  public constructor() {
    // Monitor auth state changes and redirect when authenticated
    effect(() => {
      if (this.userService.isAuthenticated() && !this.userService.isCheckingAuth()) {
        this.navigateAfterLogin(this.returnUrl());
      }
    });
  }

  private readonly destroyRef = inject(DestroyRef);

  public ngOnInit(): void {
    // Check if there's an error, status, tab, or returnUrl parameter in the URL
    this.route.queryParams.pipe(takeUntilDestroyed(this.destroyRef)).subscribe((params) => {
      if (params['error']) {
        this.errorMessage.set(String(params['error']));
      }
      if (params['registered'] === 'pending') {
        this.infoMessage.set(_('Your account has been created and is awaiting admin activation.'));
      }
      if (params['returnUrl']) {
        this.returnUrl.set(this.sanitizeReturnUrl(String(params['returnUrl'])));
      }
      if (params['tab'] === 'register' && !this.isRegistrationDisabled) {
        this.activeTab.set('register');
      }
    });
  }

  public setTab(tab: AuthTab): void {
    if (tab === 'register' && this.isRegistrationDisabled) {
      return;
    }
    if (this.activeTab() === tab) {
      return;
    }
    this.activeTab.set(tab);
    this.errorMessage.set(null);
    this.registerErrorMessage.set(null);
    this.registerSuccessMessage.set(null);
  }

  public onSubmit(): void {
    if (this.loginSignalForm().invalid() || this.loginSubmitting()) {
      return;
    }

    this.errorMessage.set(null);
    this.infoMessage.set(null);
    this.loginSubmitting.set(true);

    const formValue = this.loginModel();

    this.api
      .signIn({
        email: String(formValue.email ?? ''),
        password: String(formValue.password ?? ''),
      })
      .subscribe({
        next: (response) => {
          if (response?.results) {
            this.userService.setAuthenticatedUser(response.results);
            this.navigateAfterLogin(this.returnUrl());
            return;
          }

          this.errorMessage.set(_('Login failed'));
          this.loginSubmitting.set(false);
        },
        error: (err: HttpErrorResponse) => {
          const apiMessage = err.error?.errors?.[0];
          this.errorMessage.set(apiMessage || _('Login failed'));
          this.loginSubmitting.set(false);
        },
        complete: () => {
          this.loginSubmitting.set(false);
        },
      });
  }

  public onRegister(): void {
    if (this.registerSignalForm().invalid() || this.registerSubmitting()) {
      return;
    }

    this.registerErrorMessage.set(null);
    this.registerSuccessMessage.set(null);
    this.registerSubmitting.set(true);

    const formValue = this.registerModel();
    const currentLanguage = localStorage.getItem('locale') || 'browser';

    this.api
      .register({
        email: String(formValue.email ?? ''),
        username: String(formValue.username ?? ''),
        password: String(formValue.password ?? ''),
        name: String(formValue.username ?? ''),
        language: currentLanguage,
      })
      .subscribe({
        next: (response) => {
          this.registerSuccessMessage.set(
            response?.results?.message ?? _('Your account has been created'),
          );
          this.registerModel.set({
            username: '',
            email: '',
            password: '',
            confirmPassword: '',
          });
          this.registerSignalForm().reset();
          this.showRegisterPassword.set(false);
          this.showConfirmPassword.set(false);
        },
        error: (err: HttpErrorResponse) => {
          const apiMessage = err.error?.errors?.[0];
          this.registerErrorMessage.set(apiMessage || _('Registration failed'));
          this.registerSubmitting.set(false);
        },
        complete: () => {
          this.registerSubmitting.set(false);
        },
      });
  }

  public onFediverseSubmit(): void {
    if (this.fediverseSignalForm().invalid() || this.fediverseSubmitting()) {
      return;
    }

    this.errorMessage.set(null);
    this.infoMessage.set(null);
    this.fediverseSubmitting.set(true);

    const handleOrDomain = String(this.fediverseModel().handleOrDomain ?? '').trim();

    this.api
      .startFediverseAuth({
        handle_or_domain: handleOrDomain,
        return_url: this.returnUrl(),
      })
      .subscribe({
        next: (response) => {
          const authURL = response?.results?.authorize_url;
          if (authURL && this.isSafeAuthorizeUrl(authURL)) {
            window.location.assign(authURL);
            return;
          }
          this.errorMessage.set(_('Fediverse login failed'));
          this.fediverseSubmitting.set(false);
        },
        error: (err: HttpErrorResponse) => {
          const apiMessage = err.error?.errors?.[0];
          this.errorMessage.set(apiMessage || _('Fediverse login failed'));
          this.fediverseSubmitting.set(false);
        },
      });
  }

  private navigateAfterLogin(target: string): void {
    const safeTarget = this.sanitizeReturnUrl(target);
    if (safeTarget.startsWith('/oauth/authorize')) {
      window.location.assign(safeTarget);
      return;
    }
    void this.router.navigateByUrl(safeTarget);
  }

  private isSafeAuthorizeUrl(raw: string): boolean {
    try {
      const u = new URL(raw.trim());
      if (u.protocol === 'https:') {
        return true;
      }
      if (u.protocol === 'http:') {
        const host = u.hostname.toLowerCase();
        return host === 'localhost' || host === '127.0.0.1' || host === '[::1]';
      }
      return false;
    } catch {
      return false;
    }
  }

  private sanitizeReturnUrl(raw: string | null | undefined, fallback = '/feed'): string {
    const value = String(raw ?? '').trim();
    if (!value || !value.startsWith('/') || value.startsWith('//') || value.includes('\\')) {
      return fallback;
    }
    return value;
  }
}
