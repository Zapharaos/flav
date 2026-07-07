import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { NavigationEnd, Router, RouterLink } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';
import { filter } from 'rxjs/operators';

import { NotificationsService } from '@core/api';

/** Sidebar link to the notifications page with an unread-count badge. */
@Component({
  selector: 'app-notification-nav',
  imports: [RouterLink, TranslatePipe],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './notification-nav.component.html',
})
export class NotificationNavComponent implements OnInit {
  private readonly api = inject(NotificationsService);
  private readonly router = inject(Router);

  protected readonly unread = signal(0);

  ngOnInit(): void {
    this.refreshCount();
    this.router.events
      .pipe(filter((e) => e instanceof NavigationEnd))
      .subscribe(() => this.refreshCount());
  }

  private refreshCount(): void {
    this.api.countUnreadNotifications().subscribe((res) => this.unread.set(res['count'] ?? 0));
  }
}
