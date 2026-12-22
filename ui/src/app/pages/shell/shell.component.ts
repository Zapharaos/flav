import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { RouterLink, RouterOutlet } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';

import { AuthService } from '@core/auth';
import { CommandPaletteComponent } from '@shared/components/command-palette/command-palette.component';
import { UserAvatarComponent } from '@shared/components/user-avatar/user-avatar.component';

import { BottomNavComponent } from './bottom-nav.component';
import { MobileMenuComponent } from './mobile-menu.component';
import { SidebarNavComponent } from './sidebar-nav.component';
import { SidebarStore } from './sidebar.store';

@Component({
  selector: 'app-shell',
  imports: [
    RouterOutlet,
    RouterLink,
    TranslatePipe,
    CommandPaletteComponent,
    UserAvatarComponent,
    BottomNavComponent,
    MobileMenuComponent,
    SidebarNavComponent,
  ],
  providers: [SidebarStore],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './shell.component.html',
})
export class ShellComponent {
  private readonly auth = inject(AuthService);
  protected readonly user = this.auth.currentUser;
  protected readonly avatarVersion = this.auth.avatarVersion;
}
