import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { ActivatedRoute } from '@angular/router';
import { HttpErrorResponse } from '@angular/common/http';
import { _, TranslatePipe } from '@ngx-translate/core';
import { Api } from '../../../../core/services/api';
import { OAuthClientInfo } from '../../../../core/types/auth';
import { User } from '../../../../core/services/user';
import { PublicLayout } from '../../../../layouts/public-layout/public-layout';

@Component({
  selector: 'app-oauth-consent',
  imports: [PublicLayout, TranslatePipe],
  templateUrl: './oauth-consent.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class OAuthConsent implements OnInit {
  private route = inject(ActivatedRoute);
  private api = inject(Api);
  protected userService = inject(User);

  public readonly clientInfo = signal<OAuthClientInfo | null>(null);
  public readonly loading = signal(true);
  public readonly submitting = signal(false);
  public readonly errorMessage = signal<string | null>(null);

  public readonly clientId = signal('');
  public readonly redirectUri = signal('');
  public readonly scope = signal('');
  public readonly state = signal('');
  public readonly codeChallenge = signal('');
  public readonly codeChallengeMethod = signal('');

  public ngOnInit(): void {
    this.route.queryParams.subscribe((params) => {
      const clientId = String(params['client_id'] ?? '');
      const redirectUri = String(params['redirect_uri'] ?? '');
      const scope = String(params['scope'] ?? 'read write');
      const state = String(params['state'] ?? '');
      const codeChallenge = String(params['code_challenge'] ?? '');
      const codeChallengeMethod = String(params['code_challenge_method'] ?? '');

      this.clientId.set(clientId);
      this.redirectUri.set(redirectUri);
      this.scope.set(scope);
      this.state.set(state);
      this.codeChallenge.set(codeChallenge);
      this.codeChallengeMethod.set(codeChallengeMethod);

      if (!clientId || !redirectUri || !codeChallenge || codeChallengeMethod !== 'S256') {
        this.errorMessage.set(_('Invalid OAuth authorization request parameters.'));
        this.loading.set(false);
        return;
      }

      this.loading.set(true);
      this.api.getOAuthClientInfo(clientId).subscribe({
        next: (res) => {
          this.clientInfo.set(res.results);
          this.loading.set(false);
        },
        error: () => {
          this.errorMessage.set(_('Unknown OAuth application.'));
          this.loading.set(false);
        },
      });
    });
  }

  public onApprove(): void {
    if (this.submitting()) {
      return;
    }

    this.submitting.set(true);
    this.errorMessage.set(null);

    this.api
      .approveOAuthAuthorize({
        client_id: this.clientId(),
        redirect_uri: this.redirectUri(),
        scope: this.scope(),
        state: this.state(),
        code_challenge: this.codeChallenge(),
        code_challenge_method: this.codeChallengeMethod(),
      })
      .subscribe({
        next: (res) => {
          if (res?.results?.redirect_to) {
            window.location.assign(res.results.redirect_to);
            return;
          }
          this.errorMessage.set(_('Authorization failed.'));
          this.submitting.set(false);
        },
        error: (err: HttpErrorResponse) => {
          this.errorMessage.set(err.error?.errors?.[0] || _('Authorization failed.'));
          this.submitting.set(false);
        },
      });
  }

  public onDeny(): void {
    const uri = this.redirectUri();
    if (!uri) {
      return;
    }
    const sep = uri.includes('?') ? '&' : '?';
    const stateParam = this.state() ? `&state=${encodeURIComponent(this.state())}` : '';
    window.location.assign(`${uri}${sep}error=access_denied${stateParam}`);
  }
}
