package vantage

import (
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/vantage-sh/terraform-provider-vantage/vantage/acctest"
)

func TestAccVantageDataImportLocksDataSource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `data "vantage_data_import_locks" "test" {}`,
				Check:  resource.TestCheckResourceAttrSet("data.vantage_data_import_locks.test", "data_import_locks.#"),
			},
		},
	})
}

func TestAccVantageDataImportLock(t *testing.T) {
	if os.Getenv("VANTAGE_DATA_IMPORT_LOCK_ACC") == "" {
		t.Skip("set VANTAGE_DATA_IMPORT_LOCK_ACC=1 when the acceptance API can reach Temporal. Creating or expanding a lock lists in-flight workflows and returns 503 when Temporal is unreachable.")
	}

	recent, earlier := testAccDataImportLockMonths()
	resourceName := "vantage_data_import_lock.test"
	dataSourceName := "data.vantage_data_import_locks.test"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccDataImportLockConfig(recent),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "cost_provider", "aws"),
					resource.TestCheckResourceAttr(resourceName, "locked_until", recent),
					resource.TestCheckResourceAttrSet(resourceName, "token"),
					resource.TestCheckResourceAttrSet(resourceName, "created_at"),
					resource.TestCheckResourceAttrSet(resourceName, "created_by_token"),
					resource.TestCheckResourceAttrPair(resourceName, "id", resourceName, "token"),
					testAccCheckDataImportLockListed(dataSourceName, resourceName),
				),
			},
			{
				Config: testAccDataImportLockConfig(earlier),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "cost_provider", "aws"),
					resource.TestCheckResourceAttr(resourceName, "locked_until", earlier),
					testAccCheckDataImportLockListed(dataSourceName, resourceName),
				),
			},
			{
				Config:             testAccDataImportLockConfig(earlier),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccDataImportLockMonths() (string, string) {
	now := time.Now().UTC()
	recent := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -2, 0)
	earlier := recent.AddDate(0, -1, 0)
	return recent.Format("2006-01-02"), earlier.Format("2006-01-02")
}

func testAccDataImportLockConfig(lockedUntil string) string {
	return fmt.Sprintf(`
resource "vantage_data_import_lock" "test" {
  cost_provider = "aws"
  locked_until  = %[1]q
}

data "vantage_data_import_locks" "test" {
  depends_on = [vantage_data_import_lock.test]
}
`, lockedUntil)
}

func testAccCheckDataImportLockListed(dataSourceName, resourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		lock, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("resource %s not found", resourceName)
		}
		listed, ok := s.RootModule().Resources[dataSourceName]
		if !ok {
			return fmt.Errorf("data source %s not found", dataSourceName)
		}

		token := lock.Primary.Attributes["token"]
		count, err := strconv.Atoi(listed.Primary.Attributes["data_import_locks.#"])
		if err != nil {
			return fmt.Errorf("data_import_locks count: %w", err)
		}
		for i := 0; i < count; i++ {
			prefix := fmt.Sprintf("data_import_locks.%d.", i)
			if listed.Primary.Attributes[prefix+"token"] != token {
				continue
			}
			if listed.Primary.Attributes[prefix+"id"] != token {
				return fmt.Errorf("listed id = %s, want %s", listed.Primary.Attributes[prefix+"id"], token)
			}
			if listed.Primary.Attributes[prefix+"cost_provider"] != lock.Primary.Attributes["cost_provider"] {
				return fmt.Errorf("listed cost_provider = %s", listed.Primary.Attributes[prefix+"cost_provider"])
			}
			if listed.Primary.Attributes[prefix+"locked_until"] != lock.Primary.Attributes["locked_until"] {
				return fmt.Errorf("listed locked_until = %s", listed.Primary.Attributes[prefix+"locked_until"])
			}
			return nil
		}
		return fmt.Errorf("lock %s not found in %s", token, dataSourceName)
	}
}
