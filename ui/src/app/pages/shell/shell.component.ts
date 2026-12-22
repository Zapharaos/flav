import { ChangeDetectionStrategy, Component } from '@angular/core';
import { RouterLink, RouterOutlet } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';

import { CommandPaletteComponent } from '@shared/components/command-palette/command-palette.component';

import { BottomNavComponent } from './bottom-nav.component';
import { SidebarNavComponent } from './sidebar-nav.component';
import { SidebarStore } from './sidebar.store';

@Component({
  selector: 'app-shell',
  imports: [
    RouterOutlet,
    RouterLink,
    TranslatePipe,
    CommandPaletteComponent,
    BottomNavComponent,
    SidebarNavComponent,
  ],
  providers: [SidebarStore],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './shell.component.html',
})
export class ShellComponent {}
