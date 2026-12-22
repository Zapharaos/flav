import { ChangeDetectionStrategy, Component, signal } from '@angular/core';
import { TranslatePipe } from '@ngx-translate/core';
import { Drawer } from 'primeng/drawer';

import { SidebarNavComponent } from './sidebar-nav.component';

/**
 * Mobile-only burger menu shown in the topbar (right side). Opens a right drawer
 * with the same content as the desktop sidebar. Hidden at `md`+.
 */
@Component({
  selector: 'app-mobile-menu',
  imports: [TranslatePipe, Drawer, SidebarNavComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './mobile-menu.component.html',
})
export class MobileMenuComponent {
  protected readonly open = signal(false);
}
