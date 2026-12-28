import {
  afterNextRender,
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  input,
  output,
  signal,
  viewChild,
} from '@angular/core';
import { TranslatePipe } from '@ngx-translate/core';
import { Observable } from 'rxjs';

import { AuthImageComponent } from '@shared/components/auth-image/auth-image.component';
import { RecipeVideoComponent } from './recipe-video.component';

/** A photo (loaded through the API) or a video of the recipe `videoOf`. */
export interface LightboxSlide {
  id: string;
  load?: () => Observable<Blob>;
  videoOf?: string;
}

/**
 * Full-screen photos and videos of a recipe. Swiping is the native scroll of a
 * scroll-snap track, and the native modal dialog handles Escape, the focus and Android's
 * Back button. A slide is downloaded, in full size, the first time it is shown.
 */
@Component({
  selector: 'app-recipe-lightbox',
  imports: [TranslatePipe, AuthImageComponent, RecipeVideoComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <dialog
      #dialog
      class="fixed inset-0 m-0 p-0 w-screen h-dvh max-w-none max-h-none border-0 bg-black text-white overflow-hidden"
      [attr.aria-label]="title()"
      (close)="closed.emit()"
      (keydown.arrowleft)="onArrow($event, -1)"
      (keydown.arrowright)="onArrow($event, 1)">
      <div
        #track
        class="flex w-full h-full overflow-x-auto snap-x snap-mandatory overscroll-contain [scrollbar-width:none]"
        (scroll)="onScroll()">
        @for (slide of slides(); track slide.id; let i = $index) {
          <div class="w-full h-full shrink-0 snap-center snap-always flex items-center justify-center py-16 sm:px-16" [attr.inert]="i === index() ? null : ''">
            @if (seen().has(i)) {
              @if (slide.videoOf) {
                <app-recipe-video [recipeId]="slide.videoOf" [videoId]="slide.id" videoClass="max-w-full max-h-full" />
              } @else if (slide.load) {
                <app-auth-image
                  class="block w-full h-full"
                  imgClass="w-full h-full object-contain"
                  [load]="slide.load"
                  [cacheKey]="'recipe:' + slide.id + ':full'"
                  [alt]="title()" />
              }
            }
          </div>
        }
      </div>

      <div class="absolute top-0 inset-x-0 h-16 px-4 flex items-center justify-between gap-3">
        <span class="text-sm tabular-nums" aria-live="polite">{{ slides().length > 1 ? index() + 1 + ' / ' + slides().length : '' }}</span>
        <button type="button" class="w-11 h-11 rounded-full bg-white/10 hover:bg-white/20 transition-colors" [attr.aria-label]="'common.close' | translate" (click)="dialog.close()">
          <i class="pi pi-times"></i>
        </button>
      </div>

      @if (slides().length > 1) {
        <button type="button" class="hidden sm:block absolute left-3 top-1/2 -translate-y-1/2 w-11 h-11 rounded-full bg-white/10 hover:bg-white/20 transition-colors disabled:opacity-30" [disabled]="index() === 0" [attr.aria-label]="'recipes.previousMedia' | translate" (click)="step(-1)">
          <i class="pi pi-chevron-left"></i>
        </button>
        <button type="button" class="hidden sm:block absolute right-3 top-1/2 -translate-y-1/2 w-11 h-11 rounded-full bg-white/10 hover:bg-white/20 transition-colors disabled:opacity-30" [disabled]="index() === slides().length - 1" [attr.aria-label]="'recipes.nextMedia' | translate" (click)="step(1)">
          <i class="pi pi-chevron-right"></i>
        </button>
      }
    </dialog>
  `,
})
export class RecipeLightboxComponent {
  readonly slides = input.required<LightboxSlide[]>();
  /** Slide shown first. */
  readonly start = input(0);
  readonly title = input('');
  readonly closed = output<void>();

  protected readonly index = signal(0);
  protected readonly seen = signal<ReadonlySet<number>>(new Set());

  private readonly dialog = viewChild.required<ElementRef<HTMLDialogElement>>('dialog');
  private readonly track = viewChild.required<ElementRef<HTMLElement>>('track');

  constructor() {
    afterNextRender(() => {
      this.dialog().nativeElement.showModal();
      this.goTo(this.start(), 'instant');
      this.show(this.start());
    });
  }

  protected onScroll(): void {
    const el = this.track().nativeElement;
    const i = Math.round(el.scrollLeft / el.clientWidth);
    if (i !== this.index()) {
      el.querySelectorAll('video').forEach((v) => v.pause());
      this.show(i);
    }
  }

  protected onArrow(e: Event, delta: number): void {
    // On a video, the arrows seek.
    if (!(e.target instanceof HTMLVideoElement)) {
      e.preventDefault();
      this.step(delta);
    }
  }

  protected step(delta: number): void {
    const reduced = matchMedia('(prefers-reduced-motion: reduce)').matches;
    this.goTo(this.index() + delta, reduced ? 'instant' : 'smooth');
  }

  private goTo(i: number, behavior: ScrollBehavior): void {
    const el = this.track().nativeElement;
    el.scrollTo({ left: i * el.clientWidth, behavior });
  }

  private show(i: number): void {
    this.index.set(i);
    this.seen.update((s) => new Set(s).add(i));
  }
}
