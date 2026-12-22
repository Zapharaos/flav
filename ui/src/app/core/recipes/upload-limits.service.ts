import { Injectable, computed, inject, signal } from '@angular/core';

import { ImagesvcLimitsInfo, LimitsService } from '@core/api';

@Injectable({ providedIn: 'root' })
export class UploadLimitsService {
  private readonly api = inject(LimitsService);
  private readonly _limits = signal<ImagesvcLimitsInfo | null>(null);
  private _fetched = false;

  readonly limits = this._limits.asReadonly();

  /** Computed signals — safe to read directly in templates (OnPush-friendly). */
  readonly acceptImageMimes = computed(() => {
    const mimes = this._limits()?.allowedImageMimes;
    return mimes?.length ? mimes.join(',') : 'image/*';
  });

  readonly acceptVideoMimes = computed(() => {
    const mimes = this._limits()?.allowedVideoMimes;
    return mimes?.length ? mimes.join(',') : 'video/*';
  });

  /** Fetches limits once; subsequent calls are no-ops. */
  load(): void {
    if (this._fetched) return;
    this._fetched = true;
    this.api.getLimits().subscribe({
      next: (l) => this._limits.set(l),
      error: () => {
        this._fetched = false;
      },
    });
  }

  isImageMimeAllowed(mime: string): boolean {
    if (!mime) return true; // let server sniff unknown types
    const allowed = this._limits()?.allowedImageMimes;
    return !allowed?.length || allowed.includes(mime);
  }

  isVideoMimeAllowed(mime: string): boolean {
    if (!mime) return true; // let server sniff unknown types
    const allowed = this._limits()?.allowedVideoMimes;
    return !allowed?.length || allowed.includes(mime);
  }

  maxImageBytes(): number {
    const mb = this._limits()?.maxImageSizeMB ?? 0;
    return mb > 0 ? mb * 1024 * 1024 : Infinity;
  }

  maxVideoBytes(): number {
    const mb = this._limits()?.maxVideoSizeMB ?? 0;
    return mb > 0 ? mb * 1024 * 1024 : Infinity;
  }
}
