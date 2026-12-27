import { provideZonelessChangeDetection } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { SwUpdate, UnrecoverableStateEvent, VersionEvent } from '@angular/service-worker';
import { Subject } from 'rxjs';
import { PwaUpdateService } from './pwa-update';

class FakeSwUpdate {
  public isEnabled = true;
  public readonly versionUpdates = new Subject<VersionEvent>();
  public readonly unrecoverable = new Subject<UnrecoverableStateEvent>();
  public readonly checkForUpdate = jasmine
    .createSpy('checkForUpdate')
    .and.resolveTo(false);
  public readonly activateUpdate = jasmine
    .createSpy('activateUpdate')
    .and.resolveTo(true);
}

describe('PwaUpdateService', () => {
  it('stays disabled when SwUpdate is unavailable', async () => {
    await TestBed.configureTestingModule({
      providers: [provideZonelessChangeDetection()],
    }).compileComponents();

    const service = TestBed.inject(PwaUpdateService);
    expect(service.isEnabled()).toBe(false);
    expect(service.showBanner()).toBe(false);
    expect(await service.checkForUpdate()).toBe(false);
  });

  describe('when SwUpdate is enabled', () => {
    let fakeSwUpdate: FakeSwUpdate;
    let service: PwaUpdateService;

    beforeEach(async () => {
      fakeSwUpdate = new FakeSwUpdate();
      await TestBed.configureTestingModule({
        providers: [
          provideZonelessChangeDetection(),
          { provide: SwUpdate, useValue: fakeSwUpdate },
        ],
      }).compileComponents();

      service = TestBed.inject(PwaUpdateService);
    });

    it('shows the banner when VERSION_READY fires and can be dismissed', () => {
      expect(service.isEnabled()).toBe(true);
      expect(service.showBanner()).toBe(false);

      fakeSwUpdate.versionUpdates.next({
        type: 'VERSION_READY',
        currentVersion: { hash: 'old' },
        latestVersion: { hash: 'new' },
      });

      expect(service.updateAvailable()).toBe(true);
      expect(service.showBanner()).toBe(true);
      expect(service.checkResult()).toBe('update-available');

      service.dismiss();
      expect(service.showBanner()).toBe(false);
    });

    it('shows the banner on unrecoverable state even after dismissal', () => {
      service.dismiss();
      expect(service.showBanner()).toBe(false);

      fakeSwUpdate.unrecoverable.next({
        type: 'UNRECOVERABLE_STATE',
        reason: 'missing chunk',
      });

      expect(service.unrecoverable()).toBe(true);
      expect(service.showBanner()).toBe(true);
    });

    it('triggers checkForUpdate when server version SHA changes', () => {
      service.onServerVersion('sha-1');
      expect(fakeSwUpdate.checkForUpdate).not.toHaveBeenCalled();

      service.onServerVersion('sha-1');
      expect(fakeSwUpdate.checkForUpdate).not.toHaveBeenCalled();

      service.onServerVersion('sha-2');
      expect(fakeSwUpdate.checkForUpdate).toHaveBeenCalledTimes(1);
    });

    it('reports up-to-date when manual check finds no update', async () => {
      fakeSwUpdate.checkForUpdate.and.resolveTo(false);
      const found = await service.checkForUpdate();

      expect(found).toBe(false);
      expect(service.checkResult()).toBe('up-to-date');
      expect(service.checking()).toBe(false);
    });

    it('activates update and reloads page on activateAndReload', async () => {
      const reloadSpy = spyOn(
        service as unknown as { reloadPage: () => void },
        'reloadPage',
      ).and.stub();

      fakeSwUpdate.versionUpdates.next({
        type: 'VERSION_READY',
        currentVersion: { hash: 'old' },
        latestVersion: { hash: 'new' },
      });

      await service.activateAndReload();

      expect(fakeSwUpdate.activateUpdate).toHaveBeenCalledTimes(1);
      expect(reloadSpy).toHaveBeenCalledTimes(1);
    });
  });
});
