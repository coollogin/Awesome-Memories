package notification

import (
	"testing"

	"github.com/photoview/photoview/api/graphql/models"
)

func TestBroadcastAdminNotificationOnlyReachesAdmins(t *testing.T) {
	adminChannel := make(chan *models.Notification, 1)
	userChannel := make(chan *models.Notification, 1)

	adminID := RegisterListener(&models.User{Username: "admin", Admin: true}, adminChannel)
	t.Cleanup(func() {
		if err := DeregisterListener(adminID); err != nil {
			t.Errorf("deregister admin listener: %v", err)
		}
	})

	userID := RegisterListener(&models.User{Username: "dima", Admin: false}, userChannel)
	t.Cleanup(func() {
		if err := DeregisterListener(userID); err != nil {
			t.Errorf("deregister user listener: %v", err)
		}
	})

	notification := &models.Notification{
		Key:     "global-scanner-progress",
		Type:    models.NotificationTypeMessage,
		Header:  "Scanning media",
		Content: "1 jobs in progress",
	}

	BroadcastAdminNotification(notification)

	select {
	case got := <-adminChannel:
		if got != notification {
			t.Fatalf("admin listener received %+v, want %+v", got, notification)
		}
	default:
		t.Fatal("expected admin listener to receive scanner notification")
	}

	select {
	case got := <-userChannel:
		t.Fatalf("non-admin listener received scanner notification: %+v", got)
	default:
	}
}
