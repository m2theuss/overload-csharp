import { Component, signal } from '@angular/core';
import {FormsModule} from '@angular/forms';
@Component({
  imports: [FormsModule],
  selector: 'app-user-auth-form',
  styleUrl: './user-auth-form.scss',
  templateUrl: './user-auth-form.html',
})
export class UserAuthForm {
  actor= {nome:''}
  onSubmit(){
    alert(this.actor.nome);
  }
  myform = signal('');
}
